//go:build darwin && cgo

package keychain

import (
	"errors"
	"protonmailcli/internal/store"
	"testing"
)

func TestKeychainIdentityLock(t *testing.T) {
	dir := t.TempDir()
	item := Item{Username: "one"}
	first, err := lockAt(dir, item)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	if _, err := lockAt(dir, item); !errors.Is(err, store.ErrBusy) {
		t.Fatal("second writer acquired the same item")
	}
	item.Username = "two"
	other, err := lockAt(dir, item)
	if err != nil {
		t.Fatal(err)
	}
	other.Close()
}
