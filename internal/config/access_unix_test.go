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
