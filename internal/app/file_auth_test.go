package app

import (
	"os"
	"path/filepath"
	"testing"

	"protonmailcli/internal/config"
	"protonmailcli/internal/model"
	"protonmailcli/internal/store"
)

func TestFileAuthRejectsConcurrentMigration(t *testing.T) {
	dir := t.TempDir()
	g := globalOptions{config: filepath.Join(dir, "config.toml"), statePath: filepath.Join(dir, "state.json")}
	cfg := config.Default()
	cfg.Bridge.Username = "user@example.invalid"
	cfg.Bridge.PasswordFile = filepath.Join(dir, "password")
	if err := os.WriteFile(cfg.Bridge.PasswordFile, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	updated := cfg
	updated.Bridge.CredentialStore = "keychain"
	updated.Bridge.PasswordFile = ""
	if err := config.Save(g.config, updated); err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"login", "logout"} {
		_, err := fileAuthApp(t).dispatchWithState(accountTestRoute(t, "auth", action), g, cfg)
		if e, ok := err.(cliError); !ok || e.code != "config_changed" {
			t.Fatalf("%s: %v", action, err)
		}
		if _, err := os.Stat(g.statePath); !os.IsNotExist(err) {
			t.Fatal("unexpected state write")
		}
	}
}

func TestFileAuthReadOnlyConfigDirectory(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	cfg := config.Default()
	cfg.Bridge.Username = "user@example.invalid"
	cfg.Bridge.PasswordFile = filepath.Join(dir, "password")
	if err := os.WriteFile(cfg.Bridge.PasswordFile, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := config.Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0500); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(dir, 0700)
	prefix := []string{"--config", path, "--state", filepath.Join(t.TempDir(), "state.json"), "--json"}
	for _, action := range []string{"login", "logout"} {
		fileAuthApp(t).runAuthFixture(t, prefix, 0, "auth", action)
	}
}

func TestFileAuthHardLinkedConfig(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	cfg := config.Default()
	cfg.Bridge.Username = "user@example.invalid"
	cfg.Bridge.PasswordFile = filepath.Join(dir, "password")
	if err := os.WriteFile(cfg.Bridge.PasswordFile, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := config.Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(path, path+".copy"); err != nil {
		t.Skip(err)
	}
	prefix := []string{"--config", path, "--state", filepath.Join(dir, "state.json"), "--json"}
	for _, action := range []string{"login", "logout"} {
		fileAuthApp(t).runAuthFixture(t, prefix, 0, "auth", action)
	}
	lock, err := lockConfiguration(path)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	fileAuthApp(t).runAuthFixture(t, prefix, 6, "auth", "logout")
}

func TestFileAuthPrivateSidecar(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	cfg := config.Default()
	cfg.Bridge.Username = "user@example.invalid"
	cfg.Bridge.PasswordFile = filepath.Join(dir, "password")
	if err := os.WriteFile(cfg.Bridge.PasswordFile, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := config.Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+".credentials.lock", nil, 0000); err != nil {
		t.Fatal(err)
	}
	prefix := []string{"--config", path, "--state", filepath.Join(dir, "state.json"), "--json"}
	for _, action := range []string{"login", "logout"} {
		fileAuthApp(t).runAuthFixture(t, prefix, 0, "auth", action)
	}
}

func TestFileAuthRejectsRetargetedAlias(t *testing.T) {
	dir := t.TempDir()
	link := filepath.Join(dir, "current")
	path := filepath.Join(dir, "a")
	if err := config.Save(path, config.Default()); err != nil {
		t.Fatal(err)
	}
	if err := config.Save(path+"b", config.Default()); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(path, link); err != nil {
		t.Skip(err)
	}
	path, err := filepath.EvalSymlinks(link)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := readConfigurationSnapshot(path)
	if err != nil {
		t.Fatal(err)
	}
	lock, err := lockConfiguration(path)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := snapshot.checkFileAuth(link, path, lock); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(path+"b", link); err != nil {
		t.Fatal(err)
	}
	for _, l := range []*store.ConfigurationLock{lock, nil} {
		if e, ok := snapshot.checkFileAuth(link, path, l).(cliError); !ok || e.exit != 6 {
			t.Fatal("retargeted path accepted")
		}
	}
}

func TestFileAuthGuardedLogoutRejectsDifferentSession(t *testing.T) {
	cfg := config.Default()
	st := &model.State{}
	st.Bridge.ActiveUsername = "b"
	st.Auth.Username = "a"
	st.Auth.LoggedIn = true
	_, changed, err := fileAuthApp(t).cmdAuth(accountTestRoute(t, "auth", "logout"), globalOptions{expectAccount: "b"}, cfg, st)
	if e, ok := err.(cliError); !ok || e.exit != 2 || changed || !st.Auth.LoggedIn {
		t.Fatal("wrong session logged out")
	}
}

func TestFileAuthRejectsStateAtConfigurationLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := config.Save(path, config.Default()); err != nil {
		t.Fatal(err)
	}
	state := path + ".credentials.lock"
	for _, action := range []string{"login", "logout"} {
		fileAuthApp(t).runAuthFixture(t, []string{"--json", "--config", path, "--state", state}, 2, "auth", action)
		for _, p := range []string{state, state + ".lock"} {
			if _, err := os.Stat(p); !os.IsNotExist(err) {
				t.Fatal("created lock before overlap check")
			}
		}
	}
}

func TestFileAuthRechecksLockAlias(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	if err := config.Save(path, config.Default()); err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(dir, "CONFIG.TOML.credentials.lock")
	if _, err := os.Stat(filepath.Join(dir, "CONFIG.TOML")); err != nil {
		t.Skip("case-sensitive volume")
	}
	fileAuthApp(t).runAuthFixture(t, []string{"--json", "--config", path, "--state", state}, 2, "auth", "logout")
	info, err := os.Stat(path + ".credentials.lock")
	if !os.IsNotExist(err) {
		t.Fatalf("unexpected credential lock: %v %v", info, err)
	}
}
