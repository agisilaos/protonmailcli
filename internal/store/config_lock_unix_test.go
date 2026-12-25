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
