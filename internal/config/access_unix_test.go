//go:build unix

package config

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestMigrationPreservesUnixAccess(t *testing.T) {
	for _, mode := range []os.FileMode{0600, 0640, 0644} {
		path := filepath.Join(t.TempDir(), "config.toml")
		if err := Save(path, Default()); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
		before, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := EnableKeychain(path, Default().Bridge); err != nil {
			t.Fatal(err)
		}
		after, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if after.Mode().Perm() != mode || after.Sys().(*syscall.Stat_t).Gid != before.Sys().(*syscall.Stat_t).Gid {
			t.Fatal("migration changed file access")
		}
	}
}

func TestMigrationRawParent(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	if err := os.MkdirAll(filepath.Join(target, "child"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(target, "child"), filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(target, "config.toml")
	if err := Save(path, Default()); err != nil {
		t.Fatal(err)
	}
	if err := EnableKeychain(dir+"/link/../config.toml", Default().Bridge); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil || cfg.Bridge.CredentialStore != "keychain" {
		t.Fatal(cfg, err)
	}
}

func TestMigrationPublishesThroughOpenDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "current")
	path := filepath.Join(dir, "config.toml")
	if err := Save(path, Default()); err != nil {
		t.Fatal(err)
	}
	checks := 0
	err := EnableKeychainChecked(path, Default().Bridge, func() error {
		checks++
		if checks == 2 {
			if err := os.Rename(dir, dir+".old"); err != nil {
				return err
			}
			return Save(path, Default())
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{dir: "", dir + ".old": "keychain"} {
		got, err := Load(filepath.Join(name, "config.toml"))
		if err != nil || got.Bridge.CredentialStore != want {
			t.Fatal(name, err)
		}
	}
}

func TestMigrationRejectsConcurrentEdits(t *testing.T) {
	for _, change := range []string{"mode", "content", "identity"} {
		path := filepath.Join(t.TempDir(), "config.toml")
		if err := Save(path, Default()); err != nil {
			t.Fatal(err)
		}
		checks := 0
		err := EnableKeychainChecked(path, Default().Bridge, func() error {
			checks++
			if checks != 2 {
				return nil
			}
			switch change {
			case "mode":
				return os.Chmod(path, 0640)
			case "content":
				return os.WriteFile(path, []byte("[safety]\nallow_force_send=false\n"), 0600)
			default:
				return Save(path, Default())
			}
		})
		if err != ErrChanged {
			t.Fatalf("%s: %v", change, err)
		}
	}
}

func TestMigrationRejectsChangedStagingFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	if err := Save(path, Default()); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0660); err != nil {
		t.Fatal(err)
	}
	err := EnableKeychainChecked(path, Default().Bridge, func() error {
		files, err := filepath.Glob(filepath.Join(dir, ".config-*"))
		if err != nil || len(files) == 0 {
			return err
		}
		info, err := os.Stat(files[0])
		if err != nil || info.Mode().Perm() != 0600 {
			t.Fatal("staged file was shared")
		}
		return os.WriteFile(files[0], []byte("altered"), 0600)
	})
	if err != ErrChanged {
		t.Fatalf("expected conflict: %v", err)
	}
}

func TestSetupRejectsStagingPermissionChange(t *testing.T) {
	dir := t.TempDir()
	err := SaveChecked(filepath.Join(dir, "config.toml"), Default(), func() error {
		files, err := filepath.Glob(filepath.Join(dir, ".config-*"))
		if err != nil || len(files) != 1 {
			t.Fatal("missing staged config")
		}
		return os.Chmod(files[0], 0660)
	})
	if err != ErrChanged {
		t.Fatalf("expected permission conflict: %v", err)
	}
}

func TestSetupCleanupPreservesReplacement(t *testing.T) {
	dir := t.TempDir()
	var replacement string
	err := SaveChecked(filepath.Join(dir, "config.toml"), Default(), func() error {
		files, err := filepath.Glob(filepath.Join(dir, ".config-*"))
		if err != nil || len(files) != 1 {
			t.Fatal("missing staged config")
		}
		replacement = files[0]
		if err := os.Remove(replacement); err != nil {
			return err
		}
		return os.WriteFile(replacement, []byte("external"), 0600)
	})
	if err != ErrChanged {
		t.Fatalf("expected replacement conflict: %v", err)
	}
	got, err := os.ReadFile(replacement)
	if err != nil || string(got) != "external" {
		t.Fatal("cleanup removed replacement")
	}
}
