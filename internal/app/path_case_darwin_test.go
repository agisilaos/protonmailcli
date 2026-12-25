package app

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSetupAncestorVolumeCase(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "test"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	_, err := os.Stat(filepath.Join(dir, "TEST"))
	if setupPathsOverlap(filepath.Join(dir, "Profile", "config.toml"), filepath.Join(dir, "profile")) != (err == nil) {
		t.Fatal("incorrect volume case handling")
	}
}
