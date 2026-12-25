package app

import (
	"io"
	"path/filepath"
	"strings"
	"testing"

	"protonmailcli/internal/config"
	"protonmailcli/internal/model"
	"protonmailcli/internal/store"
)

func TestLogoutReleasesItemWhenConfigurationBusy(t *testing.T) {
	app, v := newKeychainApp(t)
	app.Stderr = io.Discard
	cfg := config.Default()
	cfg.Bridge.Username = "account@example.invalid"
	cfg.Bridge.CredentialStore = "keychain"
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := config.Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	lock, err := store.LockConfiguration(path)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	released := 0
	app.vault = observeUnlock{v, func() { released++ }}
	st := model.State{Auth: model.AuthState{Username: cfg.Bridge.Username, LoggedIn: true}}
	_, changed, err := app.cmdAuth(accountTestRoute(t, "auth", "logout", "--yes"), globalOptions{config: path}, cfg, &st)
	if ce, ok := err.(cliError); !ok || ce.exit != 6 || ce.code != "state_busy" || changed {
		t.Fatalf("configuration contention: changed=%v err=%v", changed, err)
	}
	if released != 1 || !st.Auth.LoggedIn || v.reads+v.writes+v.deletes != 0 || !lock.Valid() {
		t.Fatal("failed logout must release only its own lock and leave the session and credential alone")
	}
}

func TestLogoutReportsDeletionWhenConfigurationChangesBeforeSave(t *testing.T) {
	app, v := newKeychainApp(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	statePath := filepath.Join(dir, "state.json")
	cfg := config.Default()
	cfg.Bridge.Username = "account@example.invalid"
	cfg.Bridge.CredentialStore = "keychain"
	if err := config.Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	initial := model.State{Auth: model.AuthState{Username: cfg.Bridge.Username, LoggedIn: true}}
	if err := store.New(statePath).Save(initial); err != nil {
		t.Fatal(err)
	}
	item := credentialItem(cfg, cfg.Bridge.Username)
	v.items[item] = "fixture-password"
	app.vault = editBeforeSave{stateChangeOnDelete{v, func() {
		cfg.Bridge.SMTPPort++
		if err := config.Save(path, cfg); err != nil {
			t.Fatal(err)
		}
	}}}
	out := app.runAuthFixture(t, []string{"--json", "--config", path, "--state", statePath}, 6, "auth", "logout", "--yes")
	if !strings.Contains(out, "config_changed") || !strings.Contains(out, "Keychain password removed") || !strings.Contains(out, "not saved") {
		t.Fatal(out)
	}
	saved, err := store.New(statePath).Load()
	if err != nil || !saved.Auth.LoggedIn || saved.Auth.LastLogoutAt != nil || v.deletes != 1 || v.items[item] != "" {
		t.Fatalf("inconsistent recovery state: deletes=%d err=%v", v.deletes, err)
	}
	lock, err := store.LockConfiguration(path)
	if err != nil {
		t.Fatal(err)
	}
	lock.Close()
	writer, err := store.New(statePath).LockWriter()
	if err != nil {
		t.Fatal(err)
	}
	writer.Close()
}
