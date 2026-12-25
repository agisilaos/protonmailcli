package app

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func runWorkflow(t *testing.T, args []string, input string) (int, string) {
	t.Helper()
	return mailTransport{}.runWorkflow(t, args, input)
}

func (m mailTransport) runCLI(args []string, in io.Reader, out, errw io.Writer) int {
	return (App{transport: m}).runCLI(args, in, out, errw)
}

func (a App) runCLI(args []string, in io.Reader, out, errw io.Writer) int {
	a.Stdin, a.Stdout, a.Stderr = in, out, errw
	return a.run(args)
}

func (m mailTransport) runWorkflow(t *testing.T, args []string, input string) (int, string) {
	t.Helper()
	return (App{transport: m}).runWorkflow(t, args, input)
}

func (a App) runWorkflow(t *testing.T, args []string, input string) (int, string) {
	t.Helper()
	var out, stderr bytes.Buffer
	code := a.runCLI(args, strings.NewReader(input), &out, &stderr)
	return code, out.String()
}

func buildWorkflowCLI(t *testing.T) string {
	t.Helper()
	work := t.TempDir()
	build := exec.Command("go", "build", "-o", filepath.Join(work, "protonmailcli"), "../../cmd/protonmailcli")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v: %s", err, out)
	}
	return work
}

func latestDraftID(t *testing.T, statePath string) string {
	t.Helper()
	b, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatal(err)
	}
	var s struct {
		Drafts map[string]any `json:"drafts"`
	}
	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatal(err)
	}
	for id := range s.Drafts {
		return id
	}
	t.Fatal("no draft found")
	return ""
}

type regressionCLI struct {
	t             *testing.T
	config, state string
}

func newRegressionCLI(t *testing.T) regressionCLI {
	t.Helper()
	t.Setenv("PMAIL_USE_LOCAL_STATE", "1")
	t.Setenv("PMAIL_SMTP_PASSWORD", "")
	dir := t.TempDir()
	c := regressionCLI{t: t, config: filepath.Join(dir, "config.toml"), state: filepath.Join(dir, "data", "state.json")}
	code, out := c.run("", "setup", "--non-interactive", "--username", "before@example.invalid", "--bridge-imap-port", "1", "--bridge-smtp-port", "1")
	if code != 0 {
		t.Fatalf("setup: %d %s", code, out)
	}
	return c
}

func (c regressionCLI) run(input string, args ...string) (int, string) {
	c.t.Helper()
	var out, stderr bytes.Buffer
	argv := append([]string{"--json", "--no-input", "--config", c.config, "--state", c.state}, args...)
	code := Run(argv, strings.NewReader(input), &out, &stderr)
	return code, out.String()
}

func regressionData(t *testing.T, out string) map[string]any {
	t.Helper()
	var result struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal([]byte(out), &result); err != nil {
		t.Fatal(err)
	}
	return result.Data
}
