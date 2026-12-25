package app

import (
	"errors"
	"io"
	"path/filepath"
	"testing"

	"protonmailcli/internal/config"
	"protonmailcli/internal/model"
	"protonmailcli/internal/store"
)

func TestKeychainLoginPreviewUsesRequestedAccountWithoutAccess(t *testing.T) {
	app, v := newKeychainApp(t)
	v.unsupported = true
	app.vault = observeUnlock{v, func() { t.Error("preview acquired the credential lock") }}
	cfg := config.Default()
	cfg.Bridge.CredentialStore = "keychain"
	st := &model.State{}
	st.Bridge.ActiveUsername = "active@example.invalid"
	const requested = "other@example.invalid"
	data, changed, err := app.cmdAuth(accountTestRoute(t, "auth", "login", "--username", requested), globalOptions{dryRun: true}, cfg, st)
	preview, ok := data.(map[string]any)
	if err != nil || changed || !ok || preview["username"] != requested || preview["action"] != "login" {
		t.Fatalf("login preview: %v, changed=%v, err=%v", data, changed, err)
	}
	if st.Bridge.ActiveUsername != "active@example.invalid" || v.reads+v.writes+v.deletes != 0 {
		t.Fatal("login preview touched credentials or switched accounts")
	}
}

func TestKeychainLogoutHoldsLocksUntilPublication(t *testing.T) {
	app, v := newKeychainApp(t)
	cfg := config.Default()
	cfg.Bridge.CredentialStore = "keychain"
	cfg.Bridge.Username = "account@example.invalid"
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := config.Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	v.items[credentialItem(cfg, cfg.Bridge.Username)] = "fixture-password"
	released := 0
	app.Stderr = io.Discard
	app.vault = observeUnlock{v, func() { released++ }}
	publication := &authPublication{}
	g := globalOptions{config: path, publication: publication}
	st := &model.State{Auth: model.AuthState{Username: cfg.Bridge.Username, LoggedIn: true}}
	_, changed, err := app.cmdAuth(accountTestRoute(t, "auth", "logout", "--yes"), g, cfg, st)
	if err != nil || !changed || st.Auth.LoggedIn || st.Auth.LastLogoutAt == nil || v.deletes != 1 {
		publication.close()
		t.Fatalf("logout: changed=%v deletes=%d err=%v", changed, v.deletes, err)
	}
	if released != 0 {
		t.Error("credential lock released before publication")
	}
	if publication.check == nil {
		t.Error("missing final authorization check")
	} else if err := publication.check(); err != nil {
		t.Errorf("final authorization check failed: %v", err)
	}
	if lock, err := store.LockConfiguration(path); !errors.Is(err, store.ErrBusy) {
		if lock != nil {
			lock.Close()
		}
		t.Errorf("configuration lock not held: %v", err)
	}
	publication.close()
	if released != 1 {
		t.Fatalf("credential lock released %d times", released)
	}
	lock, err := store.LockConfiguration(path)
	if err != nil {
		t.Fatal(err)
	}
	lock.Close()
}
