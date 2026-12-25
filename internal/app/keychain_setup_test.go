package app

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"protonmailcli/internal/config"
)

func TestKeychainSetupPreview(t *testing.T) {
	app, v := newKeychainApp(t)
	path := filepath.Join(t.TempDir(), "config.toml")
	args := []string{"--config", path, "--dry-run", "setup", "--username", "user@example.invalid", "--credential-store", "keychain"}
	v.unsupported = true
	app.runAuthFixture(t, nil, 3, args...)
	v.unsupported = false
	out := app.runAuthFixture(t, nil, 0, args...)
	if !strings.Contains(out, "macOS Keychain") {
		t.Fatal(out)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) || v.writes != 0 || v.reads != 0 {
		t.Fatal("setup preview changed credentials")
	}
	app.runAuthFixture(t, args, 2, "--smtp-password-file", "unused")
}

func TestSetupCannotDowngradeUnreadableStore(t *testing.T) {
	app, _ := newKeychainApp(t)
	for _, tc := range []struct{ env, value, config string }{
		{"PMAIL_TIMEOUT", "invalid", "credential_store = 'keychain'"},
		{"PMAIL_OUTPUT", "invalid", "credential_store = 'keychain'"},
		{"PMAIL_OUTPUT", "", "credential_store = invalid"},
	} {
		t.Run(tc.env+tc.value, func(t *testing.T) {
			t.Setenv(tc.env, tc.value)
			path := filepath.Join(t.TempDir(), "config.toml")
			before := "[bridge]\n" + tc.config + "\n"
			if err := os.WriteFile(path, []byte(before), 0600); err != nil {
				t.Fatal(err)
			}
			app.runAuthFixture(t, nil, 3, "--config", path, "--no-input", "setup", "--username", "user@example.invalid")
			if b, err := os.ReadFile(path); err != nil || string(b) != before {
				t.Fatal("configuration overwritten")
			}
		})
	}
}

func TestSetupRejectsConcurrentMigration(t *testing.T) {
	app, _ := newKeychainApp(t)
	path := filepath.Join(t.TempDir(), "config.toml")
	cfg := config.Default()
	if err := config.Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	input := &editDuringSetup{strings.NewReader("\n\n\n\nuser@example.invalid\n\n"), func() {
		if err := config.EnableKeychain(path, cfg.Bridge); err != nil {
			t.Fatal(err)
		}
	}}
	var out, diag bytes.Buffer
	if code := app.runCLI([]string{"--config", path, "setup", "--interactive"}, input, &out, &diag); code != 6 || !strings.Contains(out.String(), "config_changed") {
		t.Fatalf("exit %d: %s %s", code, &out, &diag)
	}
	if got, e := config.Load(path); e != nil || got.Bridge.CredentialStore != "keychain" {
		t.Fatal("setup overwrote a migration")
	}
}

func TestKeychainWriteRechecksAfterVerification(t *testing.T) {
	app, v := newKeychainApp(t)
	peer := &workflowServer{}
	args := imapCommandArgs(t, newWorkflowServer(t, peer))
	cfg, err := config.Load(args[2])
	if err != nil {
		t.Fatal(err)
	}
	for _, replace := range []bool{false, true} {
		err := app.persistCredential(cfg, cfg.Bridge.Username, "fixture-password", false, replace, func() error {
			cmds, _ := peer.snapshot()
			if !strings.Contains(strings.Join(cmds, " "), "LOGIN") {
				t.Fatal("expected verification before check")
			}
			return configurationChanged()
		})
		if ce, ok := err.(cliError); !ok || ce.exit != 6 || v.writes != 0 {
			t.Fatalf("unexpected result: %v", err)
		}
	}
}

func TestKeychainReuseRechecksSharedItem(t *testing.T) {
	for _, remove := range []bool{false, true} {
		app, v := newKeychainApp(t)
		args := imapCommandArgs(t, newWorkflowServer(t, &workflowServer{}))
		cfg, err := config.Load(args[2])
		if err != nil {
			t.Fatal(err)
		}
		cfg.Bridge.SMTPPort = cfg.Bridge.IMAPPort
		item := credentialItem(cfg, cfg.Bridge.Username)
		v.items[item] = "fixture-password"
		input := &editDuringSetup{strings.NewReader("yes\n"), func() {
			if remove {
				delete(v.items, item)
			} else {
				v.items[item] = "rotated"
			}
		}}
		app.Stdin, app.Stderr = input, &bytes.Buffer{}
		check, outcome, err := app.setupKeychain(cfg, func() error { return nil })
		if err != nil {
			t.Fatal(err)
		}
		if err := check(); err == nil || outcome != "reused" || v.writes != 0 {
			t.Fatal("stale credential accepted")
		}
	}
}

func TestKeychainReplacementRechecksOriginal(t *testing.T) {
	for _, interactive := range []bool{false, true} {
		for _, remove := range []bool{true, false} {
			app, v := newKeychainApp(t)
			args := imapCommandArgs(t, newWorkflowServer(t, &workflowServer{}))
			cfg, err := config.Load(args[2])
			if err != nil {
				t.Fatal(err)
			}
			item := credentialItem(cfg, cfg.Bridge.Username)
			if !remove {
				v.items[item] = "rotated"
			}
			check := func() error { return app.verifyCredential(item, "original", interactive, func() error { return nil }) }
			err = app.persistCredential(cfg, cfg.Bridge.Username, "fixture-password", interactive, true, check)
			if err == nil || v.writes != 0 || v.ui != interactive || v.reads != 1 {
				t.Fatalf("replacement check failed: %v", err)
			}
		}
	}
}
