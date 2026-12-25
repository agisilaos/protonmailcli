package app

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"protonmailcli/internal/bridge"
	"protonmailcli/internal/config"
	"protonmailcli/internal/output"
)

func TestFirstRunDoctor(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "new config.toml")
	state := filepath.Join(dir, "state.json")
	if err := os.WriteFile(state, []byte("invalid state"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"human", "--json", "--plain"} {
		var out, diag bytes.Buffer
		args := []string{"--config", path, "--state", state, "doctor"}
		if mode != "human" {
			args = append([]string{mode}, args...)
		}
		if code := Run(args, strings.NewReader(""), &out, &diag); code != 3 {
			t.Fatalf("%s exit %d: %s", mode, code, &out)
		}
		if !strings.Contains(diag.String(), shellQuoteArgument(path)) {
			t.Fatal(diag.String())
		}
		switch mode {
		case "human":
			for _, s := range []string{"config_missing", "127.0.0.1:1025", "127.0.0.1:1143", "no login"} {
				if !strings.Contains(out.String(), s) {
					t.Errorf("missing %q: %s", s, &out)
				}
			}
			if !strings.Contains(diag.String(), "setup --interactive") {
				t.Error(diag.String())
			}
		case "--json":
			var result struct {
				Error output.ErrBody
				Data  struct {
					UsingDefaults bool
					ConfigPath    string
					Checks        []bridge.HealthStatus
				}
			}
			if err := json.Unmarshal(out.Bytes(), &result); err != nil || result.Error.Code != "config_missing" || !strings.Contains(result.Error.Hint, "--no-input setup --username") || !result.Data.UsingDefaults || result.Data.ConfigPath != path || len(result.Data.Checks) != 2 {
				t.Fatalf("doctor %s: %v", &out, err)
			}
		case "--plain":
			if strings.Count(out.String(), "\n") != 1 || !strings.Contains(out.String(), "\tdata\t") {
				t.Error(out.String())
			}
		}
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("doctor initialized config")
	}
	if b, err := os.ReadFile(state); err != nil || string(b) != "invalid state" {
		t.Fatal("doctor changed state")
	}
}

func TestFirstRunSetup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "team's config.toml")
	args := []string{"--config", path, "setup", "--interactive", "--bridge-host", "localhost", "--username", "test@example.invalid", "--smtp-password-file", "hidden-path"}
	var out, diag bytes.Buffer
	run := func(args []string, answers string) {
		out.Reset()
		diag.Reset()
		if code := Run(args, strings.NewReader(answers), &out, &diag); code != 0 {
			t.Fatalf("setup exit %d: %s", code, &out)
		}
		if strings.Contains(diag.String()+out.String(), "hidden-path") {
			t.Fatal("echoed password file path")
		}
	}
	run(append([]string{"--dry-run"}, args...), "\n\n\n\n\n\n")
	if _, err := os.Stat(path); !os.IsNotExist(err) || !strings.Contains(out.String(), "Preview only") {
		t.Fatal(out.String())
	}
	for _, field := range []string{"localhost", "IMAP 1143, SMTP 1025", "test@example.invalid", "path supplied (unchecked)"} {
		if !strings.Contains(out.String(), field) {
			t.Errorf("missing %q in preview: %s", field, &out)
		}
	}
	run(args, "\n\n\n\n\n\n")
	if !strings.Contains(out.String(), shellQuoteArgument(path)+" doctor") || !strings.Contains(diag.String(), "[localhost]") {
		t.Fatal(out.String(), diag.String())
	}
	cfg, err := config.Load(path)
	if err != nil || cfg.Bridge.Host != "localhost" || cfg.Bridge.Username != "test@example.invalid" || cfg.Bridge.PasswordFile != "hidden-path" {
		t.Fatal("setup lost flag defaults")
	}
	run(args, "\n127.0.0.1\n\n\nother@example.invalid\nother-file\n")
	cfg, err = config.Load(path)
	if err != nil || cfg.Bridge.Host != "127.0.0.1" || cfg.Bridge.Username != "other@example.invalid" || cfg.Bridge.PasswordFile != "other-file" {
		t.Fatal("setup ignored answers")
	}
}

func firstRunFixture(t *testing.T) config.Config {
	t.Helper()
	args := imapCommandArgs(t, newWorkflowServer(t, &workflowServer{}))
	captureWorkflowSMTP(t, args)
	cfg, err := config.Load(args[2])
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestFirstRunDoctorNextStep(t *testing.T) {
	t.Setenv("PMAIL_SMTP_PASSWORD", "fixture")
	t.Setenv("PMAIL_USE_LOCAL_STATE", "")
	t.Setenv("PMAIL_OUTPUT", "")
	cfg := firstRunFixture(t)
	cfg.Bridge.Username = "test@example.invalid"
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	if err := config.Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	var out, diag bytes.Buffer
	if code := Run([]string{"--config", path, "--state", filepath.Join(dir, "state.json"), "doctor"}, strings.NewReader(""), &out, &diag); code != 0 || !strings.Contains(out.String(), "--expect-account user@example.invalid mailbox list") {
		t.Fatalf("exit %d: %s %s", code, &out, &diag)
	}
}

func TestFirstRunMissingCredentials(t *testing.T) {
	t.Setenv("PMAIL_OUTPUT", "")
	dir := t.TempDir()
	cfg := firstRunFixture(t)
	t.Setenv("PMAIL_SMTP_PASSWORD", "")
	path := filepath.Join(dir, "config.toml")
	for _, tc := range []struct{ user, file, want string }{
		{"", "", "Set the Bridge username"},
		{"fixture@example.invalid", "", "auth login --password-file"},
		{"fixture@example.invalid", filepath.Join(dir, "missing"), "readable, nonempty"},
	} {
		cfg.Bridge.Username = tc.user
		cfg.Bridge.PasswordFile = tc.file
		if err := config.Save(path, cfg); err != nil {
			t.Fatal(err)
		}
		var out, diag bytes.Buffer
		code := Run([]string{"--json", "--config", path, "--state", filepath.Join(dir, "state.json"), "doctor"}, strings.NewReader(""), &out, &diag)
		if code != 3 || !strings.Contains(diag.String(), tc.want) || !strings.Contains(out.String(), tc.want) {
			t.Fatalf("exit %d: %s %s", code, &out, &diag)
		}
	}
}
