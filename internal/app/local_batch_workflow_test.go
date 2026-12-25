package app

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocalBatchDraftCreateAndSendManyParity(t *testing.T) {
	t.Setenv("PMAIL_USE_LOCAL_STATE", "1")
	tmp := t.TempDir()
	cfg := filepath.Join(tmp, "config.toml")
	state := filepath.Join(tmp, "state.json")

	if exit := Run([]string{"--json", "--config", cfg, "--state", state, "setup", "--non-interactive", "--username", "me@example.com"}, bytes.NewBuffer(nil), &bytes.Buffer{}, &bytes.Buffer{}); exit != 0 {
		t.Fatalf("setup failed: %d", exit)
	}

	manifest := filepath.Join(tmp, "drafts.json")
	if err := os.WriteFile(manifest, []byte(`[
{"to":["a@example.com"],"subject":"ok","body":"hello"},
{"to":["b@example.com"],"subject":"bad","body_file":"./missing.txt"}
]`), 0o600); err != nil {
		t.Fatalf("write manifest: %v", err)
	}

	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	exit := Run([]string{"--json", "--no-input", "--config", cfg, "--state", state, "draft", "create-many", "--file", manifest}, bytes.NewBuffer(nil), stdout, stderr)
	if exit != 10 {
		t.Fatalf("expected partial success exit 10, got %d stdout=%s stderr=%s", exit, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), `"success":1`) || !strings.Contains(stdout.String(), `"failed":1`) {
		t.Fatalf("unexpected batch draft response: %s", stdout.String())
	}
	if !strings.Contains(stdout.String(), `"errorCode":"validation_error"`) {
		t.Fatalf("expected validation errorCode: %s", stdout.String())
	}

	draftID := latestDraftID(t, state)
	sendManifest := filepath.Join(tmp, "sends.json")
	if err := os.WriteFile(sendManifest, []byte(`[{"draft_id":"`+draftID+`","confirm_send":"`+draftID+`"}]`), 0o600); err != nil {
		t.Fatalf("write send manifest: %v", err)
	}
	stdout.Reset()
	stderr.Reset()
	exit = Run([]string{"--json", "--no-input", "--dry-run", "--config", cfg, "--state", state, "message", "send-many", "--file", sendManifest}, bytes.NewBuffer(nil), stdout, stderr)
	if exit != 0 {
		t.Fatalf("expected exit 0, got %d stdout=%s stderr=%s", exit, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), `"dryRun":true`) || !strings.Contains(stdout.String(), `"success":1`) {
		t.Fatalf("unexpected send-many dry-run response: %s", stdout.String())
	}
}

func TestLocalSendManyAllFailedReturnsNonZero(t *testing.T) {
	t.Setenv("PMAIL_USE_LOCAL_STATE", "1")
	tmp := t.TempDir()
	cfg := filepath.Join(tmp, "config.toml")
	state := filepath.Join(tmp, "state.json")
	if exit := Run([]string{"--json", "--config", cfg, "--state", state, "setup", "--non-interactive", "--username", "me@example.com"}, bytes.NewBuffer(nil), &bytes.Buffer{}, &bytes.Buffer{}); exit != 0 {
		t.Fatalf("setup failed: %d", exit)
	}
	manifest := filepath.Join(tmp, "send-many.json")
	if err := os.WriteFile(manifest, []byte(`[{"draft_id":"missing","confirm_send":"missing"}]`), 0o600); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	exit := Run([]string{"--json", "--no-input", "--config", cfg, "--state", state, "message", "send-many", "--file", manifest}, bytes.NewBuffer(nil), stdout, stderr)
	if exit != 1 {
		t.Fatalf("expected exit 1 for all-failed batch, got %d stdout=%s stderr=%s", exit, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), `"success":0`) || !strings.Contains(stdout.String(), `"failed":1`) {
		t.Fatalf("unexpected response: %s", stdout.String())
	}
}

func TestLocalDraftCreateManyPerItemValidation(t *testing.T) {
	t.Setenv("PMAIL_USE_LOCAL_STATE", "1")
	tmp := t.TempDir()
	cfg := filepath.Join(tmp, "config.toml")
	state := filepath.Join(tmp, "state.json")
	if exit := Run([]string{"--json", "--config", cfg, "--state", state, "setup", "--non-interactive", "--username", "me@example.com"}, bytes.NewBuffer(nil), &bytes.Buffer{}, &bytes.Buffer{}); exit != 0 {
		t.Fatalf("setup failed: %d", exit)
	}
	manifest := filepath.Join(tmp, "drafts.json")
	if err := os.WriteFile(manifest, []byte(`[
{"to":["a@example.com"],"subject":"ok","body":"hello"},
{"subject":"bad","body":"missing to"}
]`), 0o600); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	stdout := &bytes.Buffer{}
	exit := Run([]string{"--json", "--no-input", "--config", cfg, "--state", state, "draft", "create-many", "--file", manifest}, bytes.NewBuffer(nil), stdout, &bytes.Buffer{})
	if exit != 10 {
		t.Fatalf("expected partial exit 10, got %d stdout=%s", exit, stdout.String())
	}
	if !strings.Contains(stdout.String(), `"errorCode":"validation_error"`) || !strings.Contains(stdout.String(), `"success":1`) {
		t.Fatalf("unexpected output: %s", stdout.String())
	}
}

func TestLocalBatchItemKeysPreventDuplicateDraftsAndSends(t *testing.T) {
	c := newRegressionCLI(t)
	manifest := `[{"to":["recipient@example.invalid"],"body":"once","idempotency_key":"draft-item"}]`
	code, first := c.run(manifest, "draft", "create-many", "--stdin")
	if code != 0 {
		t.Fatalf("create batch: %d %s", code, first)
	}
	code, second := c.run(manifest, "draft", "create-many", "--stdin")
	if code != 0 {
		t.Fatalf("replay batch: %d %s", code, second)
	}
	item := func(out string) map[string]any { return regressionData(t, out)["results"].([]any)[0].(map[string]any) }
	id := item(first)["draftId"].(string)
	if item(second)["draftId"] != id {
		t.Fatalf("key created a second draft: %s", second)
	}
	data, _ := json.Marshal([]map[string]string{{"draft_id": id, "confirm_send": id, "idempotency_key": "send-item"}})
	code, out := c.run(string(data), "message", "send-many", "--stdin")
	if code != 0 {
		t.Fatalf("send batch: %d %s", code, out)
	}
	code, out = c.run(string(data), "message", "send-many", "--stdin")
	if code != 0 {
		t.Fatalf("replay send: %d %s", code, out)
	}
	code, out = c.run("", "search", "messages")
	if code != 0 || regressionData(t, out)["count"] != float64(1) {
		t.Fatalf("send key created a duplicate message: %d %s", code, out)
	}
}
