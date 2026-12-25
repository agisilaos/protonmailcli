package app

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"protonmailcli/internal/config"
	"protonmailcli/internal/model"
)

func TestDoctorFailureExitCode(t *testing.T) {
	t.Setenv("PMAIL_USE_LOCAL_STATE", "1")
	t.Setenv("PMAIL_SMTP_PASSWORD", "secret")
	tmp := t.TempDir()
	cfg := filepath.Join(tmp, "config.toml")
	state := filepath.Join(tmp, "state.json")
	if exit := Run([]string{"--json", "--config", cfg, "--state", state, "setup", "--non-interactive", "--username", "me@example.com", "--bridge-host", "127.0.0.1", "--bridge-smtp-port", "1", "--bridge-imap-port", "1"}, bytes.NewBuffer(nil), &bytes.Buffer{}, &bytes.Buffer{}); exit != 0 {
		t.Fatalf("setup failed: %d", exit)
	}
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	exit := Run([]string{"--json", "--config", cfg, "--state", state, "doctor"}, bytes.NewBuffer(nil), stdout, stderr)
	if exit != 4 {
		t.Fatalf("expected exit 4 got %d stdout=%s stderr=%s", exit, stdout.String(), stderr.String())
	}
	if !bytes.Contains(stdout.Bytes(), []byte("bridge_unreachable")) {
		t.Fatalf("expected bridge_unreachable in stdout: %s", stdout.String())
	}
}

func TestDoctorPrereqFailureExitCode(t *testing.T) {
	t.Setenv("PMAIL_USE_LOCAL_STATE", "1")
	t.Setenv("PMAIL_SMTP_PASSWORD", "")
	tmp := t.TempDir()
	cfg := filepath.Join(tmp, "config.toml")
	state := filepath.Join(tmp, "state.json")
	unauthenticated := config.Default()
	unauthenticated.Bridge.IMAPPort = 1
	unauthenticated.Bridge.SMTPPort = 1
	if err := config.Save(cfg, unauthenticated); err != nil {
		t.Fatalf("write config: %v", err)
	}
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	exit := Run([]string{"--json", "--config", cfg, "--state", state, "doctor"}, bytes.NewBuffer(nil), stdout, stderr)
	if exit != 3 {
		t.Fatalf("expected exit 3 got %d stdout=%s stderr=%s", exit, stdout.String(), stderr.String())
	}
	if !bytes.Contains(stdout.Bytes(), []byte("doctor_prereq_failed")) {
		t.Fatalf("expected doctor_prereq_failed in stdout: %s", stdout.String())
	}
}

func TestDoctorPayloadGroups(t *testing.T) {
	cfg := config.Default()
	cfg.Bridge.Host = "127.0.0.1"
	cfg.Bridge.IMAPPort = 1
	cfg.Bridge.SMTPPort = 1
	st := &model.State{Auth: model.AuthState{Username: "me@example.com"}}
	t.Setenv("PMAIL_SMTP_PASSWORD", "secret")

	data, _, err := (App{}).cmdDoctor(cfg, st)
	if err == nil {
		t.Fatalf("expected error due to unreachable ports")
	}
	m, ok := data.(map[string]any)
	if !ok {
		t.Fatalf("expected map payload")
	}
	if _, ok := m["summary"]; !ok {
		t.Fatalf("missing summary group: %#v", m)
	}
	if _, ok := m["doctor"]; !ok {
		t.Fatalf("missing doctor group: %#v", m)
	}
}

func TestFailedDoctorIncludesDiagnosticDetails(t *testing.T) {
	c := newRegressionCLI(t)
	code, out := c.run("", "doctor")
	if code != 3 {
		t.Fatalf("doctor prerequisite result: %d %s", code, out)
	}
	data := regressionData(t, out)
	if data == nil || data["summary"] == nil || data["checks"] == nil || data["doctor"] == nil {
		t.Fatalf("failed doctor lost diagnostics: %s", out)
	}
}

func TestDoctorUsesSelectedBridgeAccount(t *testing.T) {
	c := newRegressionCLI(t)
	if err := os.WriteFile(c.config, []byte("[bridge]\nhost = '127.0.0.1'\nimap_port = 1\nsmtp_port = 1\nusername = ''\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PMAIL_SMTP_PASSWORD", "synthetic-password")
	if code, out := c.run("", "bridge", "account", "use", "--username", "selected@example.invalid"); code != 0 {
		t.Fatalf("select account: %d %s", code, out)
	}
	code, out := c.run("", "doctor")
	if code != 4 || regressionData(t, out)["summary"].(map[string]any)["authPrereqs"] != true {
		t.Fatalf("doctor ignored selected credentials: %d %s", code, out)
	}
}
