package app

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"protonmailcli/internal/bridge"
	"protonmailcli/internal/config"
	"protonmailcli/internal/keychain"
	"protonmailcli/internal/model"
)

func TestKeychainFailureAndIsolation(t *testing.T) {
	app, v := newKeychainApp(t)
	cfg := config.Default()
	cfg.Bridge.CredentialStore = "keychain"
	cfg.Bridge.Username = "user@example.invalid"
	st := &model.State{}
	id := credentialItem(cfg, cfg.Bridge.Username)
	v.items[id] = "fixture-password"
	t.Setenv("PMAIL_SMTP_PASSWORD", "inherited")
	for _, change := range []func(*config.Bridge){
		func(b *config.Bridge) { b.Username = "another" },
		func(b *config.Bridge) { b.Host = "localhost" },
		func(b *config.Bridge) { b.IMAPPort++ },
		func(b *config.Bridge) { b.SMTPPort++ },
	} {
		c := cfg
		change(&c.Bridge)
		if _, p, err := app.resolveBridgeCredentials(c, st, ""); err == nil || p != "" {
			t.Fatal("cross-account or cross-endpoint leak")
		}
	}
	v.denied = true
	cfg.AllowKeychainUI = true
	if app.keychainStatus(cfg, id.Username).Status != "authorization required" || v.ui {
		t.Fatal("interactive status")
	}
	if _, ok := app.doctorAuthPrereqs(cfg, st); ok || v.ui {
		t.Fatal("interactive doctor")
	}
	cfg.AllowKeychainUI = false
	if _, _, err := app.resolveBridgeCredentials(cfg, st, ""); err == nil || v.ui {
		t.Fatal("used environment fallback")
	}

	app.transport.send = func(bridge.SMTPConfig, bridge.SendInput) error { t.Fatal("unexpected SMTP send"); return nil }
	if _, err := app.createDraftViaMoveFallback(cfg, st, nil, "Drafts", id.Username, nil, "", "", "inherited", nil); err == nil || !strings.Contains(err.Error(), "Keychain") {
		t.Fatal("draft fallback ignored Keychain error")
	}
	cfg.Bridge.TLSCertFile = filepath.Join(t.TempDir(), "missing")
	v.denied = false
	if err := app.persistCredential(cfg, id.Username, "new", false, true, func() error { return nil }); err == nil || v.writes != 0 || v.items[id] != "fixture-password" {
		t.Fatal("unverified replacement")
	}
}

func TestUnsupportedKeychainLogin(t *testing.T) {
	if keychain.Supported {
		t.Skip("requires a build without Keychain support")
	}
	cfg := config.Default()
	cfg.Bridge.CredentialStore = "keychain"
	cfg.Bridge.Username = "user@example.invalid"
	cfg.AllowKeychainUI = true
	var diag bytes.Buffer
	a := App{Stdin: strings.NewReader(""), Stderr: &diag}
	_, _, err := a.keychainAuth(accountTestRoute(t, "auth", "login"), globalOptions{}, cfg, &model.State{})
	if e, ok := err.(cliError); !ok || e.exit != 3 || e.msg != keychain.ErrUnavailable.Error() || diag.Len() != 0 {
		t.Fatalf("%v %s", err, diag.String())
	}
}

func TestKeychainAccountHistory(t *testing.T) {
	cfg := config.Default()
	cfg.Bridge.CredentialStore = "keychain"
	cfg.Bridge.Username = "a"
	st := model.State{}
	for _, name := range []string{"a", "b", "b", "c"} {
		rememberKeychainUser(&st, name)
		st.Auth.Username = name
		st.Bridge.ActiveUsername = name
	}
	result, _, err := cmdBridge(accountTestRoute(t, "bridge", "account", "list"), cfg, &st)
	if err != nil {
		t.Fatal(err)
	}
	list := result.(bridgeAccountListResponse)
	if list.Count != 3 || list.Active != "c" || list.Accounts[2].Username != "b" || len(st.Bridge.KeychainUsernames) != 3 {
		t.Fatalf("%+v", list)
	}
}
