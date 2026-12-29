package app

import (
	"bytes"
	"flag"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"protonmailcli/internal/config"
)

func TestCompletionZsh(t *testing.T) {
	stdout := &bytes.Buffer{}
	exit := Run([]string{"completion", "zsh"}, bytes.NewBuffer(nil), stdout, &bytes.Buffer{})
	if exit != 0 {
		t.Fatalf("completion failed: %d", exit)
	}
	if !bytes.Contains(stdout.Bytes(), []byte("compdef protonmailcli")) {
		t.Fatalf("unexpected completion output: %s", stdout.String())
	}
}

func TestNormalizeExitCodeFromTypedResponse(t *testing.T) {
	r := batchResultResponse{Count: 2, Success: 1, Failed: 1, Source: "imap"}
	r.exitCode = 10
	if got := normalizeExitCode(r); got != 10 {
		t.Fatalf("expected 10 got %d", got)
	}
}

func TestLateGlobalFlagFailsFast(t *testing.T) {
	t.Setenv("PMAIL_USE_LOCAL_STATE", "1")
	tmp := t.TempDir()
	cfg := filepath.Join(tmp, "config.toml")
	state := filepath.Join(tmp, "state.json")
	if exit := Run([]string{"--json", "--config", cfg, "--state", state, "setup", "--non-interactive", "--username", "me@example.com"}, bytes.NewBuffer(nil), &bytes.Buffer{}, &bytes.Buffer{}); exit != 0 {
		t.Fatalf("setup failed: %d", exit)
	}
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	exit := Run([]string{"draft", "list", "--json", "--config", cfg, "--state", state}, bytes.NewBuffer(nil), stdout, stderr)
	if exit != 2 {
		t.Fatalf("expected usage exit 2, got %d stdout=%s stderr=%s", exit, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "global flag --json must appear before the resource") {
		t.Fatalf("unexpected error message: %s", stdout.String())
	}
}

func TestClassifyCLIError(t *testing.T) {
	cases := []struct {
		name      string
		code      string
		exit      int
		category  string
		retryable bool
	}{
		{name: "transient-known-code", code: "imap_connect_failed", exit: 4, category: "transient", retryable: true},
		{name: "safety-known-code", code: "confirmation_required", exit: 7, category: "safety", retryable: false},
		{name: "auth-known-code", code: "auth_missing", exit: 3, category: "auth", retryable: false},
		{name: "not-found-known-code", code: "not_found", exit: 5, category: "not_found", retryable: false},
		{name: "conflict-known-code", code: "idempotency_conflict", exit: 6, category: "conflict", retryable: false},
		{name: "fallback-exit-transient", code: "unknown_code", exit: 4, category: "transient", retryable: true},
		{name: "fallback-exit-config", code: "unknown_code", exit: 3, category: "config", retryable: false},
		{name: "fallback-exit-runtime", code: "unknown_code", exit: 1, category: "runtime", retryable: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := classifyCLIError(tc.code, tc.exit)
			if got.Category != tc.category || got.Retryable != tc.retryable {
				t.Fatalf("classifyCLIError(%q,%d) got %+v want category=%s retryable=%t", tc.code, tc.exit, got, tc.category, tc.retryable)
			}
		})
	}
}

func TestLoadBodyFromStdinFlag(t *testing.T) {
	body, err := loadBody(strings.NewReader("stdin body"), "", "", true)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if body != "stdin body" {
		t.Fatalf("unexpected body: %q", body)
	}
}

func TestLoadBodyRejectsMultipleBodyInputs(t *testing.T) {
	_, err := loadBody(nil, "inline", "", true)
	if err == nil {
		t.Fatalf("expected error")
	}
}

func TestUsageForFlagSet(t *testing.T) {
	fs := flag.NewFlagSet("draft create-many", flag.ContinueOnError)
	fs.String("file", "", "manifest json path or -")
	fs.Bool("stdin", false, "read manifest json from stdin")
	usage := usageForFlagSet(fs, fs.Name())
	if !strings.Contains(usage, "Usage of draft create-many:") {
		t.Fatalf("missing usage heading: %s", usage)
	}
	if !strings.Contains(usage, "-file") || !strings.Contains(usage, "-stdin") {
		t.Fatalf("missing expected flags: %s", usage)
	}
}

func TestJSONErrorEnvelopeHasCodeAndRetryable(t *testing.T) {
	t.Setenv("PMAIL_USE_LOCAL_STATE", "1")
	tmp := t.TempDir()
	cfg := config.Default()
	cfg.Bridge.Username = "me@example.com"
	cfgPath := tmp + "/config.toml"
	statePath := tmp + "/state.json"
	if err := config.Save(cfgPath, cfg); err != nil {
		t.Fatalf("save config: %v", err)
	}

	var stdout bytes.Buffer
	exit := Run([]string{"--json", "--config", cfgPath, "--state", statePath, "message", "send", "--draft-id", "missing"}, bytes.NewBuffer(nil), &stdout, io.Discard)
	if exit == 0 {
		t.Fatalf("expected non-zero exit")
	}
	out := stdout.String()
	if !strings.Contains(out, `"code":"not_found"`) {
		t.Fatalf("expected error code in json: %s", out)
	}
	if !strings.Contains(out, `"retryable":false`) {
		t.Fatalf("expected retryable marker in json: %s", out)
	}
	if !strings.Contains(out, `"category":"not_found"`) {
		t.Fatalf("expected category marker in json: %s", out)
	}
}
