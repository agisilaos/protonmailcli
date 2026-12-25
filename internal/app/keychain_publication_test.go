package app

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"protonmailcli/internal/config"
	"protonmailcli/internal/keychain"
	"protonmailcli/internal/store"
)

func TestKeychainSetupPublicationConflictReportsOutcome(t *testing.T) {
	for _, outcome := range []string{"added", "replaced", "reused"} {
		err := credentialOutcome(configurationChanged(), outcome, config.Default(), "user@example.invalid")
		if e, ok := err.(cliError); !ok || e.exit != 6 || !strings.Contains(e.msg, "password "+outcome) || !strings.Contains(e.msg, "user@example.invalid") || !strings.Contains(e.msg, "Configuration was not saved") {
			t.Fatal(err)
		}
	}
}

func TestKeychainUncertainStatePublication(t *testing.T) {
	err := authStateFailure(stateSaveError(store.ErrCheckpointUncertain), "Keychain password removed").(cliError)
	if err.exit != 1 || !strings.Contains(err.msg, "Keychain password removed") || !strings.Contains(err.hint, "published") || strings.Contains(err.hint, "not saved") {
		t.Fatal(err.msg, err.hint)
	}
}

type observeUnlock struct {
	*memoryVault
	onClose func()
}

func (v observeUnlock) Lock(keychain.Item) (io.Closer, error) { return editCloser(v.onClose), nil }

func TestKeychainLocksThroughMigrationPublication(t *testing.T) {
	app, v := newKeychainApp(t)
	args := imapCommandArgs(t, newWorkflowServer(t, &workflowServer{}))
	cfg, err := config.Load(args[2])
	if err != nil {
		t.Fatal(err)
	}
	cfg.Bridge.PasswordFile = filepath.Join(t.TempDir(), "password")
	if err := os.WriteFile(cfg.Bridge.PasswordFile, []byte("fixture-password"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := config.Save(args[2], cfg); err != nil {
		t.Fatal(err)
	}
	released := false
	app.vault = observeUnlock{v, func() {
		released = true
		saved, err := store.New(args[4]).Load()
		if err != nil || !saved.Auth.LoggedIn || saved.Auth.Username != cfg.Bridge.Username {
			t.Error("item unlocked before account publication", err)
		}
		if lock, err := store.LockConfiguration(args[2]); err == nil {
			lock.Close()
			t.Error("configuration unlocked early")
		}
	}}
	app.runAuthFixture(t, args, 0, "auth", "migrate", "--to", "keychain")
	if !released {
		t.Fatal("credential lock leaked")
	}
}
