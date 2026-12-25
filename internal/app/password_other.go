//go:build !darwin

package app

import "os"

func (a App) readHiddenPassword(*os.File) ([]byte, error) {
	return nil, authUsage("Keychain requires macOS")
}
