package app

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAuthLoginStatusLogout(t *testing.T) {
	t.Setenv("PMAIL_USE_LOCAL_STATE", "1")
	tmp := t.TempDir()
	cfg := filepath.Join(tmp, "config.toml")
	state := filepath.Join(tmp, "state.json")
	pass := filepath.Join(tmp, "bridge.pass")
	if err := os.WriteFile(pass, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}

	if exit := Run([]string{"--json", "--config", cfg, "--state", state, "setup", "--non-interactive", "--username", "me@example.com", "--smtp-password-file", pass}, bytes.NewBuffer(nil), &bytes.Buffer{}, &bytes.Buffer{}); exit != 0 {
		t.Fatalf("setup failed: %d", exit)
	}

	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	exit := Run([]string{"--json", "--config", cfg, "--state", state, "auth", "login", "--username", "me@example.com", "--password-file", pass}, bytes.NewBuffer(nil), stdout, stderr)
	if exit != 0 {
		t.Fatalf("login failed: %d stdout=%s stderr=%s", exit, stdout.String(), stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	exit = Run([]string{"--json", "--config", cfg, "--state", state, "auth", "status"}, bytes.NewBuffer(nil), stdout, stderr)
	if exit != 0 {
		t.Fatalf("status failed: %d stdout=%s stderr=%s", exit, stdout.String(), stderr.String())
	}
	if !bytes.Contains(stdout.Bytes(), []byte("\"loggedIn\":true")) {
		t.Fatalf("expected loggedIn true: %s", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	exit = Run([]string{"--json", "--config", cfg, "--state", state, "auth", "logout"}, bytes.NewBuffer(nil), stdout, stderr)
	if exit != 0 {
		t.Fatalf("logout failed: %d", exit)
	}
}

func TestBridgeAccountListAndUse(t *testing.T) {
	t.Setenv("PMAIL_USE_LOCAL_STATE", "1")
	tmp := t.TempDir()
	cfg := filepath.Join(tmp, "config.toml")
	state := filepath.Join(tmp, "state.json")
	if exit := Run([]string{"--json", "--config", cfg, "--state", state, "setup", "--non-interactive", "--username", "cfg@example.com"}, bytes.NewBuffer(nil), &bytes.Buffer{}, &bytes.Buffer{}); exit != 0 {
		t.Fatalf("setup failed: %d", exit)
	}
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	exit := Run([]string{"--json", "--config", cfg, "--state", state, "bridge", "account", "list"}, bytes.NewBuffer(nil), stdout, stderr)
	if exit != 0 {
		t.Fatalf("list failed: %d stdout=%s stderr=%s", exit, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), `"cfg@example.com"`) {
		t.Fatalf("expected configured account in list: %s", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	exit = Run([]string{"--json", "--config", cfg, "--state", state, "bridge", "account", "use", "--username", "active@example.com"}, bytes.NewBuffer(nil), stdout, stderr)
	if exit != 0 {
		t.Fatalf("use failed: %d stdout=%s stderr=%s", exit, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), `"active@example.com"`) {
		t.Fatalf("expected active username in output: %s", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	exit = Run([]string{"--json", "--config", cfg, "--state", state, "bridge", "account", "list"}, bytes.NewBuffer(nil), stdout, stderr)
	if exit != 0 {
		t.Fatalf("list after use failed: %d stdout=%s stderr=%s", exit, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), `"active":"active@example.com"`) && !strings.Contains(stdout.String(), `"active@example.com"`) {
		t.Fatalf("expected active account marker: %s", stdout.String())
	}
}

func TestLoginRejectsUnreadablePasswordContent(t *testing.T) {
	for _, kind := range []string{"directory", "empty file"} {
		t.Run(kind, func(t *testing.T) {
			c := newRegressionCLI(t)
			path := t.TempDir()
			if kind == "empty file" {
				path = filepath.Join(path, "password")
				if err := os.WriteFile(path, nil, 0600); err != nil {
					t.Fatal(err)
				}
			}
			code, out := c.run("", "auth", "login", "--username", "user@example.invalid", "--password-file", path)
			if code != 2 {
				t.Fatalf("invalid password accepted: %d %s", code, out)
			}
			code, out = c.run("", "auth", "status")
			if code != 0 || regressionData(t, out)["loggedIn"] != false {
				t.Fatalf("failed login changed session: %d %s", code, out)
			}
		})
	}
}
