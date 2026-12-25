// Package keychain stores local Bridge passwords in the user's default macOS keychain.
package keychain

import (
	"errors"
	"fmt"
	"io"
)

var (
	ErrExists      = errors.New("Keychain item already exists")
	ErrMissing     = errors.New("no saved Bridge password")
	ErrAccess      = errors.New("Keychain access denied or interaction required")
	ErrUnavailable = errors.New("macOS Keychain requires a macOS build with cgo")
)

type Item struct {
	Host, Username string
	IMAP, SMTP     int
}

// Keep the endpoint and exact username in a CLI-specific namespace.
func (i Item) service() string {
	return fmt.Sprintf("protonmailcli.bridge.v1/%q/%d/%d/%q", i.Host, i.IMAP, i.SMTP, i.Username)
}

type Store interface {
	Supported() bool
	Lock(Item) (io.Closer, error)
	Replace(Item, string, bool) error
	Read(Item, bool) (string, error)
	Add(Item, string, bool) error // Create only. An existing item returns ErrExists.
	Save(Item, string, bool) error
	Delete(Item, bool) error
}

type Native struct{}

func (Native) Supported() bool { return Supported }
