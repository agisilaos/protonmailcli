package app

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"

	"protonmailcli/internal/bridge"
	"protonmailcli/internal/config"
	"protonmailcli/internal/keychain"
	"protonmailcli/internal/model"
)

func TestDefaultCredentialStore(t *testing.T) {
	if _, ok := (App{}).credentialStore().(keychain.Native); !ok {
		t.Fatal("a zero-value App should use the native credential store")
	}
}

type pausedKeychainRead struct {
	*memoryVault
	resume <-chan struct{}
}

func (v pausedKeychainRead) Read(item keychain.Item, ui bool) (string, error) {
	password, err := v.memoryVault.Read(item, ui)
	<-v.resume
	return password, err
}

func TestConcurrentKeychainStores(t *testing.T) {
	available, saved := newKeychainApp(t)
	denied, blocked := newKeychainApp(t)
	cfg := config.Default()
	cfg.Bridge.Username = "same@example.invalid"
	cfg.Bridge.CredentialStore = "keychain"
	saved.items[credentialItem(cfg, cfg.Bridge.Username)] = "fixture-password"
	blocked.denied = true
	statusArgs := func() []string {
		dir := t.TempDir()
		path := filepath.Join(dir, "config.toml")
		if err := config.Save(path, cfg); err != nil {
			t.Fatal(err)
		}
		return []string{"--json", "--no-input", "--config", path, "--state", filepath.Join(dir, "state.json"), "auth", "status"}
	}
	first, second := statusArgs(), statusArgs()
	synctest.Test(t, func(t *testing.T) {
		resume := make(chan struct{})
		available.vault = pausedKeychainRead{saved, resume}
		var code int
		var out string
		go func() { code, out = available.runWorkflow(t, first, "") }()
		synctest.Wait()
		if saved.reads != 1 {
			close(resume)
			t.Fatal("first command did not reach its store")
		}
		otherCode, otherOut := denied.runWorkflow(t, second, "")
		close(resume)
		synctest.Wait()
		if code != 0 || !strings.Contains(out, `"status":"available"`) ||
			otherCode != 0 || !strings.Contains(otherOut, `"status":"authorization required"`) {
			t.Fatalf("status results crossed stores: %d %s / %d %s", code, out, otherCode, otherOut)
		}
		if saved.reads != 1 || blocked.reads != 1 || saved.ui || blocked.ui || strings.Contains(out+otherOut, "fixture-password") {
			t.Fatal("status must read each private store once without UI or secret disclosure")
		}
	})
}

func TestKeychainDeniedOnDraftReconnectPreservesUncertainty(t *testing.T) {
	app, v := newKeychainApp(t)
	cfg := config.Default()
	cfg.Bridge.CredentialStore = "keychain"
	cfg.Bridge.Username = "draft@example.invalid"
	v.items[credentialItem(cfg, cfg.Bridge.Username)] = "fixture-password"
	sends := 0
	app.transport.send = func(smtp bridge.SMTPConfig, _ bridge.SendInput) error {
		sends++
		if smtp.Password != "fixture-password" {
			t.Fatal("fallback used a different password")
		}
		v.denied = true
		return nil
	}
	_, err := app.createDraftViaMoveFallback(cfg, &model.State{}, nil, "Drafts", cfg.Bridge.Username, nil, "", "", "inherited", nil)
	if !errors.Is(err, bridge.ErrAppendUncertain) || sends != 1 || v.reads != 2 || v.ui {
		t.Fatalf("after SMTP acceptance: sends=%d reads=%d ui=%v err=%v", sends, v.reads, v.ui, err)
	}
}
