//go:build !darwin

package app

import "os"

func readHiddenPassword(*os.File) ([]byte, error) { return nil, authUsage("Keychain requires macOS") }
