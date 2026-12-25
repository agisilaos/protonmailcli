package app

import (
	"os"
	"path/filepath"
	"testing"

	"protonmailcli/internal/config"
	"protonmailcli/internal/store"
)

func TestSetupMissingDirectoryDetectsChangedAncestor(t *testing.T) {
	link := filepath.Join(t.TempDir(), "current")
	if err := os.Symlink(t.TempDir(), link); err != nil {
		t.Skip(err)
	}
	path := filepath.Join(link, "missing", "nested", "config.toml")
	snapshot, err := readConfigurationSnapshot(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(t.TempDir(), link); err != nil {
		t.Fatal(err)
	}
	if e, ok := snapshot.check(path).(cliError); !ok || e.exit != 6 {
		t.Fatal("changed ancestor accepted")
	}
}

func TestSetupRejectsInsertedSymlinks(t *testing.T) {
	for _, missing := range []bool{false, true} {
		dir := t.TempDir()
		path := filepath.Join(dir, "config.toml")
		if missing {
			path = filepath.Join(dir, "missing", "nested", "config.toml")
		} else if err := config.Save(path, config.Default()); err != nil {
			t.Fatal(err)
		}
		s, err := readConfigurationSnapshot(path)
		if err != nil {
			t.Fatal(err)
		}
		link := path
		if missing {
			link = filepath.Join(dir, "missing")
		} else if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(t.TempDir(), link); err != nil {
			t.Skip(err)
		}
		if e, ok := s.check(path).(cliError); !ok || e.exit != 6 {
			t.Fatal("expected configuration conflict")
		}
	}
}

func TestSetupMissingDirectoryWithForwardSlashes(t *testing.T) {
	path := filepath.ToSlash(filepath.Join(t.TempDir(), "one", "two", "config.toml"))
	snapshot, err := readConfigurationSnapshot(path)
	if err != nil || len(snapshot.missing) != 2 {
		t.Fatalf("missing directories %v, error %v", snapshot.missing, err)
	}
}

func TestKeychainRejectsRetargetedStateParent(t *testing.T) {
	link := filepath.Join(t.TempDir(), "current")
	if err := os.Symlink(t.TempDir(), link); err != nil {
		t.Skip(err)
	}
	w, err := store.New(filepath.Join(link, "state.json")).LockWriter()
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	cfg := config.Default()
	cfg.Bridge.Username = "user@example.invalid"
	publication := authPublication{writer: w}
	if err := checkSetupAccount(w, cfg); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(t.TempDir(), link); err != nil {
		t.Fatal(err)
	}
	for _, err := range []error{checkSetupAccount(w, cfg), publication.checkSelection()} {
		if e, ok := err.(cliError); !ok || e.exit != 6 {
			t.Fatalf("expected state conflict, got %v", err)
		}
	}
}

func TestSetupRejectsCoincidentPaths(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "shared")
	link := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(dir, link); err != nil {
		t.Skip(err)
	}
	for _, state := range []string{path, filepath.Join(link, "shared"), path + ".credentials.lock"} {
		fileAuthApp(t).runAuthFixture(t, []string{"--config", path, "--state", state, "--json"}, 2, "setup", "--non-interactive", "--username", "user@example.invalid")
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatal("published conflicting setup")
		}
	}
}

func TestSetupPathCaseMatchesFilesystem(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "mail")
	state := filepath.Join(dir, "MAIL")
	lock, err := lockConfiguration(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	_, err = os.Stat(state + ".credentials.lock")
	if setupPathsOverlap(cfg, state) != (err == nil) {
		t.Fatal("case comparison disagrees with filesystem")
	}
}

func TestSetupUnicodeAliasMatchesFilesystem(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "caf\u00e9")
	state := filepath.Join(dir, "cafe\u0301")
	lock, err := lockConfiguration(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	_, err = os.Stat(state + ".credentials.lock")
	if setupPathsOverlap(cfg, state) != (err == nil) {
		t.Fatal("Unicode alias comparison disagrees with filesystem")
	}
}

func TestStateWriterRejectsLockAlias(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	if err := config.Save(path, config.Default()); err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(dir, "CONFIG.TOML.credentials.lock")
	if _, err := os.Stat(filepath.Join(dir, "CONFIG.TOML")); err != nil {
		t.Skip("case-sensitive volume")
	}
	fileAuthApp(t).runAuthFixture(t, []string{"--json", "--config", path, "--state", state}, 2, "bridge", "account", "use", "--username", "a")
	if _, err := os.Stat(state); !os.IsNotExist(err) {
		t.Fatal("wrote state at credential lock")
	}
}

func TestSetupRejectsDanglingStateSymlink(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "config.toml")
	state := filepath.Join(dir, "state.json")
	if err := os.Symlink("config.toml", state); err != nil {
		t.Skip(err)
	}
	for _, prefix := range [][]string{{}, {"--dry-run"}} {
		via := filepath.Join(dir, "new") + "/../state.json"
		fileAuthApp(t).runAuthFixture(t, append(prefix, "--json", "--config", cfg, "--state", via), 2, "setup", "--non-interactive", "--username", "user@example.invalid")
		if _, err := os.Stat(filepath.Join(dir, "new")); !os.IsNotExist(err) {
			t.Fatal("setup created intermediate directory")
		}
	}
	fileAuthApp(t).runAuthFixture(t, []string{"--json", "--config", cfg, "--state", state}, 2, "setup", "--non-interactive", "--username", "user@example.invalid")
	if _, err := os.Stat(cfg); !os.IsNotExist(err) {
		t.Fatal("setup populated a dangling state alias")
	}
}

func TestSetupRejectsAncestorDestinationsBeforeProvisioning(t *testing.T) {
	for _, pair := range [][2]string{{"profile", "profile/state"}, {"profile/config", "profile"}, {"profile", "profile.credentials.lock/state"}, {"profile.lock/config", "profile"}} {
		dir := t.TempDir()
		cfg, state := filepath.Join(dir, pair[0]), filepath.Join(dir, pair[1])
		fileAuthApp(t).runAuthFixture(t, []string{"--json", "--config", cfg, "--state", state}, 2, "setup", "--non-interactive", "--username", "user@example.invalid")
		entries, err := os.ReadDir(dir)
		if err != nil || len(entries) != 0 {
			t.Fatal("created conflicting setup paths")
		}
	}
}

func TestSetupRejectsTemporaryAncestorCollisions(t *testing.T) {
	dir := t.TempDir()
	state := filepath.Join(dir, "profile")
	for _, component := range []string{"profile", "profile.lock"} {
		path := filepath.Join(dir, component) + "/../config.toml"
		fileAuthApp(t).runAuthFixture(t, []string{"--json", "--config", path, "--state", state}, 2, "setup", "--non-interactive", "--username", "user@example.invalid")
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatal("created an intermediate directory")
	}
}

func TestSetupResolvesSymlinksAfterParentTraversal(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "real")
	if err := os.Mkdir(real, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, filepath.Join(dir, "alias")); err != nil {
		t.Skip(err)
	}
	state := filepath.Join(dir, "missing") + "/../alias/profile"
	cfg := filepath.Join(real, "profile", "config.toml")
	fileAuthApp(t).runAuthFixture(t, []string{"--json", "--config", cfg, "--state", state}, 2, "setup", "--non-interactive", "--username", "user@example.invalid")
	for _, p := range []string{filepath.Join(dir, "missing"), filepath.Join(real, "profile")} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatal("created conflicting directory")
		}
	}
}

func TestSetupRejectsHardLinkedLocksAcrossDirectories(t *testing.T) {
	cfg, state := filepath.Join(t.TempDir(), "config"), filepath.Join(t.TempDir(), "state")
	if err := os.WriteFile(cfg+".credentials.lock", nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(cfg+".credentials.lock", state+".lock"); err != nil {
		t.Skip(err)
	}
	fileAuthApp(t).runAuthFixture(t, []string{"--json", "--config", cfg, "--state", state}, 2, "setup", "--non-interactive", "--username", "user@example.invalid")
}

func TestSetupKeepsExistingAliasAfterParentTraversal(t *testing.T) {
	dir := t.TempDir()
	target := t.TempDir()
	if err := os.Symlink(target, filepath.Join(dir, "alias")); err != nil {
		t.Skip(err)
	}
	cfg := filepath.Join(dir, "missing") + "/../alias/config.toml"
	fileAuthApp(t).runAuthFixture(t, []string{"--json", "--config", cfg, "--state", filepath.Join(dir, "state")}, 0, "setup", "--non-interactive", "--username", "user@example.invalid")
	if _, err := config.Load(filepath.Join(target, "config.toml")); err != nil {
		t.Fatal(err)
	}
}
