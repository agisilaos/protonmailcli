package app

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSetupDryRunPreservesConfiguration(t *testing.T) {
	for _, exists := range []bool{true, false} {
		t.Run(map[bool]string{true: "existing", false: "absent"}[exists], func(t *testing.T) {
			c := newRegressionCLI(t)
			before, err := os.ReadFile(c.config)
			if err != nil {
				t.Fatal(err)
			}
			if !exists {
				c.config = filepath.Join(filepath.Dir(c.config), "absent", "config.toml")
			}
			code, out := c.run("", "--dry-run", "setup", "--non-interactive", "--username", "after@example.invalid")
			if code != 0 {
				t.Fatalf("preview: %d %s", code, out)
			}
			after, err := os.ReadFile(c.config)
			if exists && (err != nil || !bytes.Equal(before, after)) {
				t.Fatalf("dry-run changed config: %s (%v)", after, err)
			}
			if !exists && !os.IsNotExist(err) {
				t.Fatalf("dry-run created config: %s (%v)", after, err)
			}
			data := regressionData(t, out)
			if data["dryRun"] != true || data["configured"] != false {
				t.Fatalf("preview claimed a write: %s", out)
			}
		})
	}
}

func TestFirstDryRunDoesNotCreateState(t *testing.T) {
	c := newRegressionCLI(t)
	code, out := c.run("", "--dry-run", "filter", "create", "--name", "audit", "--contains", "audit", "--add-tag", "audit")
	if code != 0 {
		t.Fatalf("preview: %d %s", code, out)
	}
	if _, err := os.Stat(filepath.Dir(c.state)); !os.IsNotExist(err) {
		t.Fatalf("dry-run created state directory: %v", err)
	}
}

func TestInvalidExistingConfigurationIsNotReportedMissing(t *testing.T) {
	for _, source := range []string{"file", "environment"} {
		t.Run(source, func(t *testing.T) {
			c := newRegressionCLI(t)
			if source == "file" {
				if err := os.WriteFile(c.config, []byte("[safety]\nallow_force_send = invalid\n"), 0600); err != nil {
					t.Fatal(err)
				}
			} else {
				t.Setenv("PMAIL_TIMEOUT", "invalid")
			}
			code, out := c.run("", "auth", "status")
			if code != 3 || !strings.Contains(out, `"code":"config_error"`) || strings.Contains(out, "setup first") {
				t.Fatalf("invalid configuration was misdiagnosed: %d %s", code, out)
			}
		})
	}
}
