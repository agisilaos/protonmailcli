package app

import (
	"io"
	"os"
	"strings"
	"testing"

	"protonmailcli/internal/config"
	"protonmailcli/internal/model"
)

func BenchmarkAccountRoute(b *testing.B) {
	b.Setenv("PMAIL_USE_LOCAL_STATE", "0")
	dir := b.TempDir()
	path, password := dir+"/config.toml", dir+"/password"
	if err := os.WriteFile(password, []byte("fixture-password"), 0600); err != nil {
		b.Fatal(err)
	}
	for _, tc := range []struct {
		name, store string
		args        []string
		preview     bool
		wantCode    string
	}{
		{"fileLogin", "file", []string{"auth", "login", "--username", "user", "--password-file", password}, true, ""},
		{"keychainLogin", "keychain", []string{"auth", "login", "--username", "other"}, true, ""},
		// A logout preview skips confirmation entirely.
		{"logoutDeclined", "keychain", []string{"auth", "logout", "--yes=false"}, false, "confirmation_required"},
		{"migration", "file", []string{"auth", "migrate", "--to", "keychain"}, true, ""},
		{"accountUse", "file", []string{"bridge", "account", "use", "--username", "other"}, true, ""},
		{"status", "file", []string{"auth", "status"}, true, ""},
	} {
		b.Run(tc.name, func(b *testing.B) {
			cfg := config.Default()
			cfg.Bridge.Username = "user"
			cfg.Bridge.PasswordFile = password
			cfg.Bridge.CredentialStore = tc.store
			if err := config.Save(path, cfg); err != nil {
				b.Fatal(err)
			}
			vault := &memoryVault{}
			a := App{vault: vault, Stderr: io.Discard}
			g := globalOptions{config: path, dryRun: tc.preview, noInput: true}
			var st model.State
			b.ReportAllocs()
			for b.Loop() {
				leaf := newLeafCommand(tc.args)
				if _, handled, err := leaf.offlineHelp(g, io.Discard); handled || err != nil {
					b.Fatal(handled, err)
				}
				if err := leaf.validateArguments(); err != nil {
					b.Fatal(err)
				}
				data, _, err := a.dispatch(leaf.route(), g, cfg, &st)
				if tc.wantCode != "" {
					if errorCodeFromErr(err, "") != tc.wantCode {
						b.Fatal(err)
					}
				} else if err != nil || data == nil {
					b.Fatal(data, err)
				}
			}
			if vault.reads+vault.writes+vault.deletes != 0 {
				b.Fatal("unexpected credential access")
			}
		})
	}
}

func BenchmarkSetupPreviewCLI(b *testing.B) {
	b.Setenv("PMAIL_USE_LOCAL_STATE", "0")
	dir := b.TempDir()
	args := []string{"--json", "--no-input", "--dry-run", "--config", dir + "/config.toml", "--state", dir + "/state.json",
		"setup", "--non-interactive", "--credential-store", "file", "--username", "user", "--profile", "work",
		"--bridge-host", "localhost", "--bridge-smtp-port", "1025", "--smtp-implicit-tls", "--bridge-imap-port", "1143"}
	b.ReportAllocs()
	for b.Loop() {
		if code := Run(args, strings.NewReader(""), io.Discard, io.Discard); code != 0 {
			b.Fatal(code)
		}
	}
}

// Stop before the configuration snapshot to isolate setup flag handling and error output.
func BenchmarkSetupInvalidPortCLI(b *testing.B) {
	b.Setenv("PMAIL_USE_LOCAL_STATE", "0")
	dir := b.TempDir()
	args := []string{"--json", "--no-input", "--dry-run", "--config", dir + "/config.toml", "--state", dir + "/state.json",
		"setup", "--username", "user", "--bridge-smtp-port", "0"}
	b.ReportAllocs()
	for b.Loop() {
		if code := Run(args, strings.NewReader(""), io.Discard, io.Discard); code != 2 {
			b.Fatal(code)
		}
	}
}
