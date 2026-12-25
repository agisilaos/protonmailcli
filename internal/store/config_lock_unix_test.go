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

func TestConfigurationLockPrivatePublication(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0660); err != nil {
		t.Fatal(err)
	}
	lock, err := LockConfiguration(path)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	check := func(mode os.FileMode) {
		info, err := os.Stat(path + ".credentials.lock")
		if err != nil || info.Mode().Perm() != mode {
			t.Fatalf("expected %o: %v %v", mode, info, err)
		}
	}
	if err := lock.PublishPrivate(func() error {
		check(0600)
		if other, err := LockConfiguration(path); err != ErrBusy {
			if other != nil {
				other.Close()
			}
			t.Fatalf("expected contention, got %v", err)
		}
		check(0600)
		return os.ErrInvalid
	}); err == nil {
		t.Fatal("expected failure")
	}
	check(0660)
	if err := lock.PublishPrivate(func() error { return os.Chmod(path, 0600) }); err != nil {
		t.Fatal(err)
	}
	check(0600)
}

func TestConfigurationLockCreationRequiresOwner(t *testing.T) {
	info, err := os.Stat(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if !canCreateConfigLock(info, os.Geteuid()) || canCreateConfigLock(info, os.Geteuid()+1) {
		t.Fatal("unexpected lock creation policy")
	}
}

func TestConfigurationAndStateLockReplacement(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "config")
	state := filepath.Join(dir, "state")
	c, err := LockConfiguration(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	s, err := New(state).LockWriter()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for path, valid := range map[string]func() bool{cfg + ".credentials.lock": c.Valid, state + ".lock": s.Valid} {
		if !valid() {
			t.Fatal("valid lock rejected")
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0600); err != nil {
			t.Fatal(err)
		}
		if valid() {
			t.Fatal("lost lock accepted")
		}
	}
}
