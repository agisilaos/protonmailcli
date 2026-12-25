package app

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"protonmailcli/internal/bridge"
	"protonmailcli/internal/config"
)

func TestPB15IMAPSendUsesConfiguredTimeout(t *testing.T) {
	s := &workflowServer{}
	args := imapCommandArgs(t, newWorkflowServer(t, s))
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go func() {
		c, e := l.Accept()
		if e == nil {
			defer c.Close()
			time.Sleep(time.Second)
		}
	}()
	cfg, err := config.Load(args[2])
	if err != nil {
		t.Fatal(err)
	}
	cfg.Timeout = "100ms"
	cfg.Bridge.SMTPPort = l.Addr().(*net.TCPAddr).Port
	if err := config.Save(args[2], cfg); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	code, out := runWorkflow(t, append(args, "message", "send", "--draft-id", "41", "--confirm-send", "41"), "")
	if code != 4 || time.Since(start) > 500*time.Millisecond {
		t.Fatalf("exit=%d elapsed=%v out=%s", code, time.Since(start), out)
	}
}

func TestPB14IMAPBatchPassesExplicitTLSTrust(t *testing.T) {
	s := &workflowServer{}
	args := imapCommandArgs(t, newWorkflowServer(t, s))
	cfg, err := config.Load(args[2])
	if err != nil {
		t.Fatal(err)
	}
	certificate, err := os.ReadFile(cfg.Bridge.TLSCertFile)
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := os.WriteFile(filepath.Join(home, "synthetic-bridge.pem"), certificate, 0600); err != nil {
		t.Fatal(err)
	}
	cfg.Bridge.TLSCertFile = "~/synthetic-bridge.pem"
	if err := config.Save(args[2], cfg); err != nil {
		t.Fatal(err)
	}
	old := smtpSendFn
	t.Cleanup(func() { smtpSendFn = old })
	smtpSendFn = func(got bridge.SMTPConfig, _ bridge.SendInput) error {
		if got.TLSCertFile != config.Expand(cfg.Bridge.TLSCertFile) {
			return fmt.Errorf("missing explicit TLS trust path: %q", got.TLSCertFile)
		}
		return nil
	}
	code, out := runWorkflow(t, append(args, "message", "send-many", "--stdin"), `[{"draft_id":"41","confirm_send":"41"}]`)
	if code != 0 {
		t.Fatalf("exit=%d out=%s", code, out)
	}
}
