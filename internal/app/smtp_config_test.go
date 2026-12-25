package app

import (
	"os"
	"strings"
	"testing"

	"protonmailcli/internal/config"
)

func TestBridgeSMTPModeFromConfig(t *testing.T) {
	for _, tc := range []struct {
		toml          string
		implicit, bad bool
	}{
		{"", false, false},
		{"tls = true", false, false},
		{"tls = false", false, false},
		{"smtp_implicit_tls = false", false, false},
		{"smtp_implicit_tls = true", true, false},
		{"smtp_implicit_tls = \"true\"", false, true},
	} {
		path := t.TempDir() + "/config.toml"
		if err := os.WriteFile(path, []byte("[bridge]\nsmtp_port = 1025\n"+tc.toml+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
		cfg, err := config.Load(path)
		if (err != nil) != tc.bad {
			t.Fatalf("%v %v", tc, err)
		}
		if tc.bad {
			continue
		}
		smtp := bridgeSMTPConfig(cfg, "fake", "fake", nil)
		if smtp.ImplicitTLS != tc.implicit || smtp.Port != 1025 {
			t.Fatal(tc)
		}
	}
}

func TestImplicitSMTPPendingRecovery(t *testing.T) {
	for _, mode := range []string{"single", "batch", "item", "follow-up"} {
		t.Run(mode, func(t *testing.T) {
			args, input, _ := sendRecoveryArgs(t, mode)
			enableImplicitSMTP(t, args)
			sent := captureWorkflowSMTPWithCompletion(t, args, false)
			for attempt := 1; attempt <= 2; attempt++ {
				code, out := runWorkflow(t, args, input)
				if code != 4 || len(sent()) != 1 || !strings.Contains(out, "uncertain") || !strings.Contains(out, `"retryable":false`) {
					t.Fatalf("attempt %d, exit %d, deliveries %d: %s", attempt, code, len(sent()), out)
				}
			}
		})
	}
}
