//go:build unix

package store

import (
	"os"
	"path/filepath"
	"testing"
)

func TestConfigurationLockUsesSharedPermissions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []os.FileMode{0644, 0640, 0600} {
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
		lock, err := LockConfiguration(path)
		if err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(path + ".credentials.lock")
		lock.Close()
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != mode {
			t.Fatalf("got %v, want %v", info.Mode(), mode)
		}
	}
}

func TestConfigurationLockRejectsRetargetedParent(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	link := filepath.Join(t.TempDir(), "current")
	if err := os.Symlink(a, link); err != nil {
		t.Fatal(err)
	}
	for _, present := range []bool{false, true} {
		if present {
			for _, dir := range []string{a, b} {
				if err := os.WriteFile(filepath.Join(dir, "config.toml"), nil, 0600); err != nil {
					t.Fatal(err)
				}
			}
		}
		lock, err := LockConfiguration(filepath.Join(link, "config.toml"))
		if err != nil {
			t.Fatal(err)
		}
		if !lock.Valid() {
			t.Fatal("unexpected invalid lock")
		}
		if err := os.Remove(link); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(b, link); err != nil {
			t.Fatal(err)
		}
		if lock.Valid() {
			t.Fatal("retargeted configuration accepted")
		}
		lock.Close()
		a, b = b, a
	}
}
