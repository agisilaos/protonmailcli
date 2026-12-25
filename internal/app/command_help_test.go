package app

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func TestSubcommandHelpWritesUsageToInjectedStdout(t *testing.T) {
	t.Setenv("PMAIL_USE_LOCAL_STATE", "1")
	tmp := t.TempDir()
	cfg := filepath.Join(tmp, "config.toml")
	state := filepath.Join(tmp, "state.json")
	if exit := Run([]string{"--json", "--config", cfg, "--state", state, "setup", "--non-interactive", "--username", "me@example.com"}, bytes.NewBuffer(nil), &bytes.Buffer{}, &bytes.Buffer{}); exit != 0 {
		t.Fatalf("setup failed: %d", exit)
	}

	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	exit := Run([]string{"--config", cfg, "--state", state, "message", "send", "--help"}, bytes.NewBuffer(nil), stdout, stderr)
	if exit != 0 {
		t.Fatalf("expected help exit 0 got %d stderr=%s", exit, stderr.String())
	}
	if !strings.Contains(stdout.String(), "Usage of message send:") {
		t.Fatalf("missing usage on stdout: %s", stdout.String())
	}
}

func TestBatchHelpDoesNotRequireBridgeAuth(t *testing.T) {
	tmp := t.TempDir()
	cfg := filepath.Join(tmp, "config.toml")
	state := filepath.Join(tmp, "state.json")

	t.Setenv("PMAIL_USE_LOCAL_STATE", "0")
	t.Setenv("PMAIL_SMTP_PASSWORD", "")
	if exit := Run([]string{"--config", cfg, "--state", state, "setup", "--non-interactive", "--username", "me@example.com"}, bytes.NewBuffer(nil), &bytes.Buffer{}, &bytes.Buffer{}); exit != 0 {
		t.Fatalf("setup failed: %d", exit)
	}

	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	exit := Run([]string{"--json", "--config", cfg, "--state", state, "draft", "create-many", "--help"}, bytes.NewBuffer(nil), stdout, stderr)
	if exit != 0 {
		t.Fatalf("draft create-many --help failed: exit=%d stdout=%s stderr=%s", exit, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "\"usage\":\"Usage of draft create-many:") {
		t.Fatalf("expected usage field in json stdout: %s", stdout.String())
	}
	if strings.Contains(stdout.String(), "auth_missing") || strings.Contains(stderr.String(), "auth_missing") {
		t.Fatalf("help path should not require auth: stdout=%s stderr=%s", stdout.String(), stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	exit = Run([]string{"--json", "--config", cfg, "--state", state, "message", "send-many", "--help"}, bytes.NewBuffer(nil), stdout, stderr)
	if exit != 0 {
		t.Fatalf("message send-many --help failed: exit=%d stdout=%s stderr=%s", exit, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "\"usage\":\"Usage of message send-many:") {
		t.Fatalf("expected usage field in json stdout: %s", stdout.String())
	}
	if strings.Contains(stdout.String(), "auth_missing") || strings.Contains(stderr.String(), "auth_missing") {
		t.Fatalf("help path should not require auth: stdout=%s stderr=%s", stdout.String(), stderr.String())
	}
}

func TestLocalBatchHelpIncludesUsageJSON(t *testing.T) {
	t.Setenv("PMAIL_USE_LOCAL_STATE", "1")
	tmp := t.TempDir()
	cfg := filepath.Join(tmp, "config.toml")
	state := filepath.Join(tmp, "state.json")
	if exit := Run([]string{"--config", cfg, "--state", state, "setup", "--non-interactive", "--username", "me@example.com"}, bytes.NewBuffer(nil), &bytes.Buffer{}, &bytes.Buffer{}); exit != 0 {
		t.Fatalf("setup failed: %d", exit)
	}

	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	exit := Run([]string{"--json", "--config", cfg, "--state", state, "draft", "create-many", "--help"}, bytes.NewBuffer(nil), stdout, stderr)
	if exit != 0 {
		t.Fatalf("draft create-many --help failed: exit=%d stdout=%s stderr=%s", exit, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "\"usage\":\"Usage of draft create-many:") {
		t.Fatalf("expected usage field in json stdout: %s", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	exit = Run([]string{"--json", "--config", cfg, "--state", state, "message", "send-many", "--help"}, bytes.NewBuffer(nil), stdout, stderr)
	if exit != 0 {
		t.Fatalf("message send-many --help failed: exit=%d stdout=%s stderr=%s", exit, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "\"usage\":\"Usage of message send-many:") {
		t.Fatalf("expected usage field in json stdout: %s", stdout.String())
	}
}

func TestMessageSendHelpJSON(t *testing.T) {
	t.Setenv("PMAIL_USE_LOCAL_STATE", "1")
	tmp := t.TempDir()
	cfg := filepath.Join(tmp, "config.toml")
	state := filepath.Join(tmp, "state.json")
	if exit := Run([]string{"--config", cfg, "--state", state, "setup", "--non-interactive", "--username", "me@example.com"}, bytes.NewBuffer(nil), &bytes.Buffer{}, &bytes.Buffer{}); exit != 0 {
		t.Fatalf("setup failed: %d", exit)
	}
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	exit := Run([]string{"--json", "--config", cfg, "--state", state, "message", "send", "--help"}, bytes.NewBuffer(nil), stdout, stderr)
	if exit != 0 {
		t.Fatalf("message send --help failed: exit=%d stdout=%s stderr=%s", exit, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "\"help\":\"message send\"") || !strings.Contains(stdout.String(), "\"usage\":\"Usage of message send:") {
		t.Fatalf("unexpected help payload: %s", stdout.String())
	}
}

func TestMessageSendHelpIMAPWithoutAuth(t *testing.T) {
	tmp := t.TempDir()
	cfg := filepath.Join(tmp, "config.toml")
	state := filepath.Join(tmp, "state.json")
	if exit := Run([]string{"--config", cfg, "--state", state, "setup", "--non-interactive", "--username", "me@example.com"}, bytes.NewBuffer(nil), &bytes.Buffer{}, &bytes.Buffer{}); exit != 0 {
		t.Fatalf("setup failed: %d", exit)
	}
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	exit := Run([]string{"--json", "--config", cfg, "--state", state, "message", "send", "--help"}, bytes.NewBuffer(nil), stdout, stderr)
	if exit != 0 {
		t.Fatalf("message send --help failed: exit=%d stdout=%s stderr=%s", exit, stdout.String(), stderr.String())
	}
	if strings.Contains(stdout.String(), "auth_missing") || strings.Contains(stderr.String(), "auth_missing") {
		t.Fatalf("help should not require auth: stdout=%s stderr=%s", stdout.String(), stderr.String())
	}
}

func TestMailboxResolveAndSearchHelpIMAPWithoutAuth(t *testing.T) {
	tmp := t.TempDir()
	cfg := filepath.Join(tmp, "config.toml")
	state := filepath.Join(tmp, "state.json")
	if exit := Run([]string{"--config", cfg, "--state", state, "setup", "--non-interactive", "--username", "me@example.com"}, bytes.NewBuffer(nil), &bytes.Buffer{}, &bytes.Buffer{}); exit != 0 {
		t.Fatalf("setup failed: %d", exit)
	}

	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	exit := Run([]string{"--json", "--config", cfg, "--state", state, "mailbox", "resolve", "--help"}, bytes.NewBuffer(nil), stdout, stderr)
	if exit != 0 {
		t.Fatalf("mailbox resolve --help failed: exit=%d stdout=%s stderr=%s", exit, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "\"help\":\"mailbox resolve\"") || !strings.Contains(stdout.String(), "\"usage\":\"Usage of mailbox resolve:") {
		t.Fatalf("unexpected mailbox help payload: %s", stdout.String())
	}
	if strings.Contains(stdout.String(), "auth_missing") || strings.Contains(stderr.String(), "auth_missing") {
		t.Fatalf("mailbox resolve help should not require auth: stdout=%s stderr=%s", stdout.String(), stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	exit = Run([]string{"--json", "--config", cfg, "--state", state, "search", "messages", "--help"}, bytes.NewBuffer(nil), stdout, stderr)
	if exit != 0 {
		t.Fatalf("search messages --help failed: exit=%d stdout=%s stderr=%s", exit, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "\"help\":\"search messages\"") || !strings.Contains(stdout.String(), "\"usage\":\"Usage of search:") {
		t.Fatalf("unexpected search help payload: %s", stdout.String())
	}
	if strings.Contains(stdout.String(), "auth_missing") || strings.Contains(stderr.String(), "auth_missing") {
		t.Fatalf("search help should not require auth: stdout=%s stderr=%s", stdout.String(), stderr.String())
	}
}

func TestTagAndFilterHelpWithoutAuthOrBridge(t *testing.T) {
	tmp := t.TempDir()
	cfg := filepath.Join(tmp, "config.toml")
	state := filepath.Join(tmp, "state.json")
	if exit := Run([]string{"--config", cfg, "--state", state, "setup", "--non-interactive", "--username", "me@example.com"}, bytes.NewBuffer(nil), &bytes.Buffer{}, &bytes.Buffer{}); exit != 0 {
		t.Fatalf("setup failed: %d", exit)
	}

	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	exit := Run([]string{"--json", "--config", cfg, "--state", state, "tag", "create", "--help"}, bytes.NewBuffer(nil), stdout, stderr)
	if exit != 0 {
		t.Fatalf("tag create --help failed: exit=%d stdout=%s stderr=%s", exit, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "\"help\":\"tag create\"") || !strings.Contains(stdout.String(), "\"usage\":\"Usage of tag create:") {
		t.Fatalf("unexpected tag help payload: %s", stdout.String())
	}
	if strings.Contains(stdout.String(), "auth_missing") || strings.Contains(stderr.String(), "auth_missing") {
		t.Fatalf("tag help should not require auth: stdout=%s stderr=%s", stdout.String(), stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	exit = Run([]string{"--json", "--config", cfg, "--state", state, "filter", "create", "--help"}, bytes.NewBuffer(nil), stdout, stderr)
	if exit != 0 {
		t.Fatalf("filter create --help failed: exit=%d stdout=%s stderr=%s", exit, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "\"help\":\"filter create\"") || !strings.Contains(stdout.String(), "\"usage\":\"Usage of filter create:") {
		t.Fatalf("unexpected filter help payload: %s", stdout.String())
	}
}
