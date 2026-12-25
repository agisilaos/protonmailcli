//go:build darwin && cgo

package app

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"protonmailcli/internal/config"
	"protonmailcli/internal/keychain"
	"protonmailcli/internal/store"
)

type setupLockProbe struct {
	*memoryVault
	state string
	t     *testing.T
}

func (v setupLockProbe) Add(i keychain.Item, password string, ui bool) error {
	w, err := store.New(v.state).LockWriter()
	if w != nil {
		w.Close()
	}
	if !errors.Is(err, store.ErrBusy) {
		v.t.Fatal("setup did not lock account selection")
	}
	return v.memoryVault.Add(i, password, ui)
}

// A pseudo-terminal drives the real password reader while the child uses
// only synthetic credentials, a loopback TLS peer and an in-memory store.
func TestKeychainTerminal(t *testing.T) {
	if os.Getenv("PMAIL_TEST_TERMINAL_CHILD") == "1" {
		app, v := newKeychainApp(t)
		peer := &workflowServer{}
		args := imapCommandArgs(t, newWorkflowServer(t, peer))
		cfg, err := config.Load(args[2])
		if err != nil {
			t.Fatal(err)
		}
		cfg.Bridge.SMTPPort = cfg.Bridge.IMAPPort
		cfg.Bridge.Username = " synthetic@example.invalid "
		dir := t.TempDir()
		app.vault = setupLockProbe{v, filepath.Join(dir, "state.json"), t}
		path := filepath.Join(dir, "config.toml")
		for _, cmd := range [][]string{
			{"setup", "--username", cfg.Bridge.Username, "--bridge-imap-port", fmt.Sprint(cfg.Bridge.IMAPPort), "--bridge-smtp-port", fmt.Sprint(cfg.Bridge.IMAPPort), "--tls-cert-file", cfg.Bridge.TLSCertFile},
			{"auth", "login"},
			{"auth", "logout"},
		} {
			prefix := []string{"--config", path, "--state", filepath.Join(dir, "state.json")}
			loginUnlocked := false
			if cmd[1] == "login" {
				app.vault = observeUnlock{v, func() {
					loginUnlocked = true
					saved, err := store.New(prefix[3]).Load()
					if err != nil || !saved.Auth.LoggedIn || saved.Auth.Username != cfg.Bridge.Username {
						t.Error("credential unlocked before login publication", err)
					}
				}}
			}
			if cmd[0] == "setup" {
				for range 2 {
					if code := app.runCLI(append(prefix, cmd...), os.Stdin, os.Stdout, os.Stderr); code != 1 || v.writes != 0 {
						t.Fatalf("interrupted setup exit %d", code)
					}
				}
			}
			if code := app.runCLI(append(prefix, cmd...), os.Stdin, os.Stdout, os.Stderr); code != 0 {
				t.Fatalf("%v exit %d", cmd, code)
			}
			if cmd[0] == "setup" {
				saved, e := config.Load(path)
				if e != nil || saved.Bridge.CredentialStore != "keychain" || v.items[credentialItem(cfg, cfg.Bridge.Username)] != "first-fixture" {
					t.Fatal("setup failed")
				}
				path = filepath.Join(dir, "second.toml")
				if code := app.runCLI(append([]string{"--config", path, "--state", prefix[3]}, cmd...), os.Stdin, os.Stdout, os.Stderr); code != 0 || v.writes != 1 {
					t.Fatal("reuse failed")
				}
				if err := os.Symlink(path, path+".link"); err != nil {
					t.Fatal(err)
				}
				path += ".link"
			} else if cmd[1] == "login" {
				app.vault = v
				if !loginUnlocked {
					t.Fatal("login credential lock leaked")
				}
				if v.items[credentialItem(cfg, cfg.Bridge.Username)] != "next-fixture" {
					t.Fatal("rotation failed")
				}
			}
		}
		state, err := store.New(filepath.Join(dir, "state.json")).Load()
		if err != nil || len(state.Bridge.KeychainUsernames) != 1 || state.Bridge.KeychainUsernames[0] != cfg.Bridge.Username {
			t.Fatal("login history did not survive logout")
		}
		if len(v.items) != 0 || v.deletes != 1 || v.writes != 2 {
			t.Fatal("unexpected credential changes")
		}
		return
	}
	const script = `
import os,pty,sys,subprocess,select,termios,signal,fcntl
master,slave=pty.openpty()
flags=fcntl.fcntl(slave,fcntl.F_GETFL)
p=subprocess.Popen([sys.argv[1],'-test.run=^TestKeychainTerminal$'],stdin=slave,stdout=slave,stderr=slave)
buf=b''
def send(prompt,answer,hidden=False):
 global buf
 while prompt not in buf:
  if not select.select([master],[],[],5)[0]: raise RuntimeError("prompt timeout: "+repr(prompt))
  buf+=os.read(master,4096)
  if b'first-fixture' in buf or b'next-fixture' in buf: raise RuntimeError("password echoed")
 if prompt.startswith(b'Remove') and b'Verified IMAP login and saved' not in buf: raise RuntimeError('missing login summary')
 buf=buf.split(prompt,1)[1]
 if hidden and termios.tcgetattr(slave)[3] & termios.ECHO:
  import time
  for _ in range(100):
   if not termios.tcgetattr(slave)[3] & termios.ECHO: break
   time.sleep(.01)
  else: raise RuntimeError("visible password")
 if answer is False:
  p.send_signal(signal.SIGINT)
  return
 if not hidden and (flags^fcntl.fcntl(slave,fcntl.F_GETFL)) & os.O_NONBLOCK: raise RuntimeError((prompt,flags,fcntl.fcntl(slave,fcntl.F_GETFL)))
 if not hidden and not termios.tcgetattr(slave)[3] & termios.ECHO: raise RuntimeError("echo not restored")
 os.write(master,answer+b'\n' if answer is not None else b'\x04')
try:
 for i in [-2,-1,0,1]:
  for prompt in [b'Profile [',b'Bridge host [',b'Bridge SMTP port [',b'Bridge IMAP port [',b'Bridge username/email [']:
   send(prompt,b' synthetic@example.invalid ' if b'username' in prompt else b'')
  if i==-2: send(b'Bridge password (hidden)',False,True)
  elif i==-1: send(b'Bridge password (hidden)',None,True)
  elif i==0: send(b'Bridge password (hidden)',b'first-fixture',True)
  else: send(b'Reuse the saved Bridge password?',b'y')
 send(b'Bridge password (hidden)',b'next-fixture',True)
 send(b'Remove the saved Keychain password',b'y')
 sys.exit(p.wait(timeout=5))
finally:
 if p.poll() is None: p.kill()
 os.close(master)
 os.close(slave)
`
	cmd := exec.CommandContext(t.Context(), "python3", "-c", script, os.Args[0])
	cmd.Env = append(os.Environ(), "PMAIL_TEST_TERMINAL_CHILD=1", "PMAIL_OUTPUT=human")
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("terminal interaction: %v %s", err, strings.TrimSpace(string(b)))
	}
}
