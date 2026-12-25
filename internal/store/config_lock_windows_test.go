package store

import (
	"os"
	"path/filepath"
	"testing"
)

func TestConfigurationLockIgnoresUnrelatedDirectory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.Mkdir(path+".credentials", 0700); err != nil {
		t.Fatal(err)
	}
	lock, err := LockConfiguration(path)
	if err != nil {
		t.Fatal(err)
	}
	lock.Close()
}
