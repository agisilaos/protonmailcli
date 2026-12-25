package app

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"protonmailcli/internal/config"
	"protonmailcli/internal/keychain"
	"protonmailcli/internal/model"
	"protonmailcli/internal/store"
)

func TestLogoutEOFIsNotConfirmation(t *testing.T) {
	app, v := newKeychainApp(t)
	cfg := config.Default()
	cfg.Bridge.Username = "user@example.invalid"
	cfg.AllowKeychainUI = true
	for _, answer := range []string{"", "y"} {
		app.Stdin, app.Stderr = strings.NewReader(answer), &bytes.Buffer{}
		_, _, err := app.keychainAuth(accountTestRoute(t, "auth", "logout"), globalOptions{}, cfg, &model.State{})
		if ce, ok := err.(cliError); !ok || ce.exit != 7 || v.deletes != 0 {
			t.Fatalf("EOF: %v", err)
		}
	}
}

func TestLogoutRechecksConfirmedEndpoint(t *testing.T) {
	app, v := newKeychainApp(t)
	cfg := config.Default()
	cfg.Bridge.Username = "user@example.invalid"
	cfg.Bridge.CredentialStore = "keychain"
	cfg.AllowKeychainUI = true
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := config.Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	out := app.runAuthFixture(t, []string{"--config", path, "--state", path + ".state", "--json"}, 0, "--dry-run", "auth", "logout")
	for _, field := range []string{`"host":"127.0.0.1"`, `"imapPort":1143`, `"smtpPort":1025`, cfg.Bridge.Username} {
		if !strings.Contains(out, field) {
			t.Fatal(out)
		}
	}
	input := &editDuringSetup{strings.NewReader("yes\n"), func() {
		changed := cfg
		changed.Bridge.SMTPPort++
		if err := config.Save(path, changed); err != nil {
			t.Fatal(err)
		}
	}}
	var prompt bytes.Buffer
	app.Stdin, app.Stderr = input, &prompt
	_, _, err := app.keychainAuth(accountTestRoute(t, "auth", "logout"), globalOptions{config: path}, cfg, &model.State{})
	if ce, ok := err.(cliError); !ok || ce.exit != 6 || v.deletes != 0 || !strings.Contains(prompt.String(), "IMAP 1143, SMTP 1025") {
		t.Fatalf("err %v prompt %s", err, &prompt)
	}
}

func TestKeychainStatusPreviewAndLogoutNotice(t *testing.T) {
	app, v := newKeychainApp(t)
	cfg := config.Default()
	cfg.Bridge.CredentialStore = "keychain"
	cfg.Bridge.Username = "user@example.invalid"
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	if err := config.Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	prefix := []string{"--json", "--config", path, "--state", filepath.Join(dir, "state.json")}
	out := app.runAuthFixture(t, prefix, 0, "--dry-run", "auth", "status")
	if !strings.Contains(out, `"action":"status"`) || v.reads != 0 {
		t.Fatal(out)
	}
	var result, diag bytes.Buffer
	code := app.runCLI(append(prefix, "--no-input", "auth", "logout", "--yes"), strings.NewReader(""), &result, &diag)
	if code != 0 || v.deletes != 1 || !strings.Contains(diag.String(), credentialTarget(cfg, cfg.Bridge.Username)) {
		t.Fatalf("exit %d, diagnostics %s", code, &diag)
	}
}

func TestKeychainLogoutRemembersSelectedAccount(t *testing.T) {
	app, _ := newKeychainApp(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	cfg := config.Default()
	cfg.Bridge.CredentialStore = "keychain"
	cfg.Bridge.Username = "a@example.invalid"
	if err := config.Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	prefix := []string{"--config", path, "--state", filepath.Join(dir, "state.json"), "--json"}
	app.runAuthFixture(t, prefix, 0, "bridge", "account", "use", "--username", " b@example.invalid ")
	app.runAuthFixture(t, prefix, 0, "auth", "logout", "--yes")
	app.runAuthFixture(t, prefix, 0, "bridge", "account", "use", "--username", cfg.Bridge.Username)
	if out := app.runAuthFixture(t, prefix, 0, "bridge", "account", "list"); !strings.Contains(out, " b@example.invalid ") {
		t.Fatal(out)
	}
}

func TestKeychainLogoutPreservesOtherSession(t *testing.T) {
	app, _ := newKeychainApp(t)
	path := filepath.Join(t.TempDir(), "config.toml")
	cfg := config.Default()
	cfg.Bridge.CredentialStore = "keychain"
	if err := config.Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	st := &model.State{}
	st.Auth.Username = "a"
	st.Auth.LoggedIn = true
	st.Bridge.ActiveUsername = "b"
	app.Stderr = &bytes.Buffer{}
	_, _, err := app.keychainAuth(accountTestRoute(t, "auth", "logout", "--yes"), globalOptions{config: path}, cfg, st)
	if err != nil || !st.Auth.LoggedIn || st.Auth.LastLogoutAt != nil {
		t.Fatalf("unrelated session changed: %v", err)
	}
}

type stateChangeOnDelete struct {
	*memoryVault
	edit func()
}

func (v stateChangeOnDelete) Delete(i keychain.Item, ui bool) error {
	v.edit()
	return v.memoryVault.Delete(i, ui)
}

type editBeforeSave struct{ stateChangeOnDelete }

type publicationLock struct {
	*memoryVault
	checked bool
	edit    func()
}

func (l *publicationLock) Close() error { return nil }

func (l *publicationLock) Valid() bool {
	if l.deletes > 0 {
		if l.checked {
			l.edit()
		}
		l.checked = true
	}
	return true
}

func (v editBeforeSave) Lock(keychain.Item) (io.Closer, error) {
	return &publicationLock{memoryVault: v.memoryVault, edit: v.edit}, nil
}

func (v editBeforeSave) Delete(i keychain.Item, ui bool) error {
	return v.memoryVault.Delete(i, ui)
}

func TestKeychainLogoutRechecksAfterAuthorization(t *testing.T) {
	for _, late := range []bool{false, true} {
		t.Run(map[bool]string{false: "during deletion", true: "before save"}[late], func(t *testing.T) {
			app, v := newKeychainApp(t)
			dir := t.TempDir()
			path := filepath.Join(dir, "config.toml")
			state := filepath.Join(dir, "state.json")
			cfg := config.Default()
			cfg.Bridge.CredentialStore = "keychain"
			cfg.Bridge.Username = "a"
			if err := config.Save(path, cfg); err != nil {
				t.Fatal(err)
			}
			v.items[credentialItem(cfg, "a")] = "fixture-password"
			change := stateChangeOnDelete{v, func() {
				if err := os.WriteFile(state, []byte(`{"bridge":{"activeUsername":"b"}}`), 0600); err != nil {
					t.Fatal(err)
				}
			}}
			app.vault = change
			if late {
				app.vault = editBeforeSave{change}
			}
			out := app.runAuthFixture(t, []string{"--json", "--config", path, "--state", state}, 6, "auth", "logout", "--yes")
			saved, err := store.New(state).Load()
			if err != nil || saved.Bridge.ActiveUsername != "b" || !strings.Contains(out, "Keychain password removed") {
				t.Fatal(out, err)
			}
		})
	}
}

func TestKeychainLogoutPreservesConcurrentHistory(t *testing.T) {
	app, v := newKeychainApp(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	state := filepath.Join(dir, "state.json")
	cfg := config.Default()
	cfg.Bridge.CredentialStore = "keychain"
	cfg.Bridge.Username = "a"
	if err := config.Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	app.vault = stateChangeOnDelete{v, func() {
		if err := os.WriteFile(state, []byte(`{"bridge":{"keychainUsernames":["new"]}}`), 0600); err != nil {
			t.Fatal(err)
		}
	}}
	app.runAuthFixture(t, []string{"--json", "--config", path, "--state", state}, 6, "auth", "logout", "--yes")
	saved, err := store.New(state).Load()
	if err != nil || len(saved.Bridge.KeychainUsernames) != 1 || saved.Bridge.KeychainUsernames[0] != "new" {
		t.Fatal("lost account history")
	}
}
