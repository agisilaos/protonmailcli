//go:build unix

package config

import (
	"os"
	"syscall"
)

func preserveAccess(f *os.File, original os.FileInfo) error {
	mode := original.Mode().Perm()
	before := original.Sys().(*syscall.Stat_t)
	info, err := f.Stat()
	if err != nil {
		return err
	}
	after := info.Sys().(*syscall.Stat_t)
	uid, gid := -1, -1
	if before.Uid != after.Uid {
		uid = int(before.Uid)
	}
	if before.Gid != after.Gid && (mode>>3)&7 != mode&7 {
		gid = int(before.Gid)
	}
	if uid != -1 || gid != -1 {
		if err := f.Chown(uid, gid); err != nil {
			return err
		}
	}
	return f.Chmod(mode)
}

func sameOwner(a, b os.FileInfo) bool {
	x, y := a.Sys().(*syscall.Stat_t), b.Sys().(*syscall.Stat_t)
	return x.Uid == y.Uid && x.Gid == y.Gid
}
