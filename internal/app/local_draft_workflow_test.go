package app

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSetupNonInteractiveAndDraftFlow(t *testing.T) {
	t.Setenv("PMAIL_USE_LOCAL_STATE", "1")
	tmp := t.TempDir()
	cfg := filepath.Join(tmp, "config.toml")
	state := filepath.Join(tmp, "state.json")

	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}

	exit := Run([]string{"--json", "--config", cfg, "--state", state, "setup", "--non-interactive", "--username", "me@example.com"}, bytes.NewBuffer(nil), stdout, stderr)
	if exit != 0 {
		t.Fatalf("setup exit=%d stderr=%s stdout=%s", exit, stderr.String(), stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	exit = Run([]string{"--json", "--config", cfg, "--state", state, "draft", "create", "--to", "a@example.com", "--subject", "hello", "--body", "body"}, bytes.NewBuffer(nil), stdout, stderr)
	if exit != 0 {
		t.Fatalf("draft create exit=%d stderr=%s stdout=%s", exit, stderr.String(), stdout.String())
	}
	var env map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	if ok, _ := env["ok"].(bool); !ok {
		t.Fatalf("expected ok=true got %v", env)
	}
	data, _ := env["data"].(map[string]any)
	if path, _ := data["createPath"].(string); path != "local_state" {
		t.Fatalf("expected createPath=local_state got %q payload=%v", path, data)
	}
	if source, _ := data["source"].(string); source != "local" {
		t.Fatalf("expected source=local got %q payload=%v", source, data)
	}
}

func TestDraftCreateOmitsZeroSentAt(t *testing.T) {
	t.Setenv("PMAIL_USE_LOCAL_STATE", "1")
	tmp := t.TempDir()
	cfg := filepath.Join(tmp, "config.toml")
	state := filepath.Join(tmp, "state.json")

	if exit := Run([]string{"--json", "--config", cfg, "--state", state, "setup", "--non-interactive", "--username", "me@example.com"}, bytes.NewBuffer(nil), &bytes.Buffer{}, &bytes.Buffer{}); exit != 0 {
		t.Fatalf("setup failed: %d", exit)
	}

	stdout := &bytes.Buffer{}
	exit := Run([]string{"--json", "--config", cfg, "--state", state, "draft", "create", "--to", "a@example.com", "--subject", "s", "--body", "b"}, bytes.NewBuffer(nil), stdout, &bytes.Buffer{})
	if exit != 0 {
		t.Fatalf("draft create failed: %d stdout=%s", exit, stdout.String())
	}
	if strings.Contains(stdout.String(), `"sentAt"`) {
		t.Fatalf("expected sentAt to be omitted from create response: %s", stdout.String())
	}

	b, err := os.ReadFile(state)
	if err != nil {
		t.Fatalf("read state: %v", err)
	}
	if strings.Contains(string(b), `"sentAt":"0001-01-01T00:00:00Z"`) {
		t.Fatalf("expected zero sentAt to be omitted in state: %s", string(b))
	}
}

func TestLocalDraftCreatePreviewReturnsPlan(t *testing.T) {
	c := newRegressionCLI(t)
	code, out := c.run("", "--dry-run", "draft", "create", "--to", "preview@example.invalid", "--body", "Preview")
	data := regressionData(t, out)
	draft, ok := data["draft"].(map[string]any)
	if code != 0 || data["action"] != "draft.create" || data["wouldCreate"] != true || data["source"] != "local" || data["createPath"] != "local_state" || !ok || draft["id"] != nil || draft["createdAt"] != nil {
		t.Fatalf("expected a creation plan without a draft receipt: exit=%d %s", code, out)
	}
	if _, present := draft["tags"]; present {
		t.Fatalf("untagged draft preview should omit optional tags: %s", out)
	}
	if _, err := os.Stat(c.state); !os.IsNotExist(err) {
		t.Fatalf("preview wrote state: %v", err)
	}
}

func TestInvalidArgumentsCannotDeleteDraft(t *testing.T) {
	c := newRegressionCLI(t)
	code, out := c.run("", "draft", "create", "--to", "recipient@example.invalid", "--body", "keep me")
	if code != 0 {
		t.Fatalf("create: %d %s", code, out)
	}
	id := regressionData(t, out)["draft"].(map[string]any)["id"].(string)
	code, out = c.run("", "draft", "delete", "--draft-id", id, "garbage", "--unexpected-option")
	if code != 2 {
		t.Fatalf("malformed delete must fail before changes: %d %s", code, out)
	}
	if code, out = c.run("", "draft", "get", "--draft-id", id); code != 0 {
		t.Fatalf("draft was changed by malformed command: %d %s", code, out)
	}
}

func TestLiteralGlobalFlagCanBeDraftBody(t *testing.T) {
	c := newRegressionCLI(t)
	code, out := c.run("", "draft", "create", "--to", "recipient@example.invalid", "--body", "--json")
	if code != 0 {
		t.Fatalf("literal value rejected: %d %s", code, out)
	}
	if got := regressionData(t, out)["draft"].(map[string]any)["body"]; got != "--json" {
		t.Fatalf("body = %v", got)
	}
}

func TestDraftUpdateCanClearSubjectAndBody(t *testing.T) {
	c := newRegressionCLI(t)
	code, out := c.run("", "draft", "create", "--to", "recipient@example.invalid", "--subject", "old subject", "--body", "old body")
	if code != 0 {
		t.Fatalf("create: %d %s", code, out)
	}
	id := regressionData(t, out)["draft"].(map[string]any)["id"].(string)
	code, out = c.run("", "draft", "update", "--draft-id", id, "--subject", "", "--body", "")
	if code != 0 {
		t.Fatalf("update: %d %s", code, out)
	}
	code, out = c.run("", "draft", "get", "--draft-id", id)
	if code != 0 {
		t.Fatalf("get: %d %s", code, out)
	}
	draft := regressionData(t, out)["draft"].(map[string]any)
	if draft["subject"] != "" || draft["body"] != "" {
		t.Fatalf("fields were not cleared: %s", out)
	}
}
