package app

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocalSendIncludesSendPath(t *testing.T) {
	t.Setenv("PMAIL_USE_LOCAL_STATE", "1")
	tmp := t.TempDir()
	cfg := filepath.Join(tmp, "config.toml")
	state := filepath.Join(tmp, "state.json")

	if exit := Run([]string{"--json", "--config", cfg, "--state", state, "setup", "--non-interactive", "--username", "me@example.com"}, bytes.NewBuffer(nil), &bytes.Buffer{}, &bytes.Buffer{}); exit != 0 {
		t.Fatalf("setup failed: %d", exit)
	}
	if exit := Run([]string{"--json", "--config", cfg, "--state", state, "draft", "create", "--to", "a@example.com", "--subject", "hello", "--body", "body"}, bytes.NewBuffer(nil), &bytes.Buffer{}, &bytes.Buffer{}); exit != 0 {
		t.Fatalf("create failed: %d", exit)
	}
	draftID := latestDraftID(t, state)
	stdout := &bytes.Buffer{}
	exit := Run([]string{"--json", "--no-input", "--dry-run", "--config", cfg, "--state", state, "message", "send", "--draft-id", draftID, "--confirm-send", draftID}, bytes.NewBuffer(nil), stdout, &bytes.Buffer{})
	if exit != 0 {
		t.Fatalf("send failed: %d stdout=%s", exit, stdout.String())
	}
	if !strings.Contains(stdout.String(), `"sendPath":"local_state"`) {
		t.Fatalf("missing sendPath in response: %s", stdout.String())
	}
	if !strings.Contains(stdout.String(), `"source":"local"`) {
		t.Fatalf("missing source in response: %s", stdout.String())
	}
}

func TestSendRequiresConfirmWhenNoInput(t *testing.T) {
	t.Setenv("PMAIL_USE_LOCAL_STATE", "1")
	tmp := t.TempDir()
	cfg := filepath.Join(tmp, "config.toml")
	state := filepath.Join(tmp, "state.json")

	setupExit := Run([]string{"--json", "--config", cfg, "--state", state, "setup", "--non-interactive", "--username", "me@example.com"}, bytes.NewBuffer(nil), &bytes.Buffer{}, &bytes.Buffer{})
	if setupExit != 0 {
		t.Fatalf("setup failed: %d", setupExit)
	}
	createExit := Run([]string{"--json", "--config", cfg, "--state", state, "draft", "create", "--to", "a@example.com", "--subject", "hello", "--body", "body"}, bytes.NewBuffer(nil), &bytes.Buffer{}, &bytes.Buffer{})
	if createExit != 0 {
		t.Fatalf("create failed: %d", createExit)
	}

	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	exit := Run([]string{"--json", "--no-input", "--config", cfg, "--state", state, "message", "send", "--draft-id", latestDraftID(t, state)}, bytes.NewBuffer(nil), stdout, stderr)
	if exit != 7 {
		t.Fatalf("expected exit 7, got %d; stdout=%s stderr=%s", exit, stdout.String(), stderr.String())
	}
	if !bytes.Contains(stdout.Bytes(), []byte("confirmation_required")) {
		t.Fatalf("expected confirmation_required in stdout: %s", stdout.String())
	}
}

func TestSendForceWarningUsesInjectedStderr(t *testing.T) {
	t.Setenv("PMAIL_USE_LOCAL_STATE", "1")
	tmp := t.TempDir()
	cfg := filepath.Join(tmp, "config.toml")
	state := filepath.Join(tmp, "state.json")

	if exit := Run([]string{"--json", "--config", cfg, "--state", state, "setup", "--non-interactive", "--username", "me@example.com"}, bytes.NewBuffer(nil), &bytes.Buffer{}, &bytes.Buffer{}); exit != 0 {
		t.Fatalf("setup failed: %d", exit)
	}
	if exit := Run([]string{"--json", "--config", cfg, "--state", state, "draft", "create", "--to", "a@example.com", "--subject", "hello", "--body", "body"}, bytes.NewBuffer(nil), &bytes.Buffer{}, &bytes.Buffer{}); exit != 0 {
		t.Fatalf("create failed: %d", exit)
	}

	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	draftID := latestDraftID(t, state)
	exit := Run(
		[]string{"--json", "--dry-run", "--config", cfg, "--state", state, "message", "send", "--draft-id", draftID, "--force"},
		bytes.NewBuffer(nil),
		stdout,
		stderr,
	)
	if exit != 0 {
		t.Fatalf("send failed: %d stdout=%s stderr=%s", exit, stdout.String(), stderr.String())
	}
	if !strings.Contains(stderr.String(), "warning: forcing send by policy override") {
		t.Fatalf("expected warning in injected stderr: %s", stderr.String())
	}
}

func TestLocalSendNeedsNoSMTPConnection(t *testing.T) {
	c := newRegressionCLI(t)
	code, out := c.run("", "draft", "create", "--to", "recipient@example.invalid", "--body", "local only")
	if code != 0 {
		t.Fatalf("create: %d %s", code, out)
	}
	id := regressionData(t, out)["draft"].(map[string]any)["id"].(string)
	code, out = c.run("", "message", "send", "--draft-id", id, "--confirm-send", id)
	if code != 0 {
		t.Fatalf("local send must succeed with SMTP unavailable: %d %s", code, out)
	}
	data := regressionData(t, out)
	messageID := data["message"].(map[string]any)["id"].(string)
	code, out = c.run("", "message", "get", "--message-id", messageID)
	if code != 0 || regressionData(t, out)["message"].(map[string]any)["body"] != "local only" {
		t.Fatalf("local message missing: %d %s", code, out)
	}
}

func TestDevNullRequiresSendConfirmation(t *testing.T) {
	c := newRegressionCLI(t)
	code, out := c.run("", "draft", "create", "--to", "friend@example.invalid", "--body", "preview")
	if code != 0 {
		t.Fatal(out)
	}
	id := regressionData(t, out)["draft"].(map[string]any)["id"].(string)
	in, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	var stdout, stderr bytes.Buffer
	code = Run([]string{"--json", "--dry-run", "--config", c.config, "--state", c.state, "message", "send", "--draft-id", id}, in, &stdout, &stderr)
	if code != 7 || !strings.Contains(stdout.String(), `"code":"confirmation_required"`) {
		t.Fatalf("send from null device returned %d: %s", code, stdout.String())
	}
}
