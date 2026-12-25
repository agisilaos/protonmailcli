package app

import (
	"fmt"
	"io"
	"os"
	"strings"
	"syscall"

	"protonmailcli/internal/config"
)

func readPasswordFile(path string) (string, error) {
	raw, _, err := readPasswordSource(path)
	return strings.TrimSpace(raw), err
}

func readPasswordSource(path string) (string, os.FileInfo, error) {
	// Open nonblocking so a FIFO cannot stall the command before f.Stat().
	f, err := os.OpenFile(config.Expand(path), os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return "", nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", nil, err
	}
	if !info.Mode().IsRegular() {
		return "", nil, fmt.Errorf("password-file must be a regular file")
	}
	const maxPasswordBytes = 64 * 1024
	b, err := io.ReadAll(io.LimitReader(f, maxPasswordBytes+1))
	if err != nil {
		return "", nil, err
	}
	if len(b) > maxPasswordBytes {
		return "", nil, fmt.Errorf("password-file exceeds 64 KiB")
	}
	raw := string(b)
	clear(b)
	if strings.TrimSpace(raw) == "" {
		return "", nil, fmt.Errorf("password-file must contain a nonempty password")
	}
	return raw, info, nil
}
