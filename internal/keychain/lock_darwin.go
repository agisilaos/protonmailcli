//go:build darwin && cgo

package keychain

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"os/user"
	"path/filepath"
	"strconv"

	"protonmailcli/internal/store"
)

// Resolve the login directory independently of HOME and profile overrides.
func (Native) Lock(item Item) (io.Closer, error) {
	account, err := user.LookupId(strconv.Itoa(os.Geteuid()))
	if err != nil {
		return nil, err
	}
	return lockAt(filepath.Join(account.HomeDir, "Library", "Application Support", "protonmailcli", "credential-locks"), item)
}

func lockAt(dir string, item Item) (io.Closer, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	name := fmt.Sprintf("%x", sha256.Sum256([]byte(item.service())))
	return store.New(filepath.Join(dir, name)).LockWriter()
}
