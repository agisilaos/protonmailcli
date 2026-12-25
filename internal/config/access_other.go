//go:build !unix

package config

import "os"

func preserveAccess(f *os.File, original os.FileInfo) error {
	return f.Chmod(original.Mode().Perm())
}
func sameOwner(a, b os.FileInfo) bool { return true }
