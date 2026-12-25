package app

import (
	"fmt"
	"io"
	"os"

	"golang.org/x/sys/unix"
)

// In canonical mode Ctrl-D can return zero bytes without a syscall error.
// Read a complete line and treat that response as EOF, never as a retry.
func readHiddenPassword(file *os.File) (password []byte, err error) {
	fd := int(file.Fd())
	prior, err := unix.IoctlGetTermios(fd, unix.TIOCGETA)
	if err != nil {
		return nil, err
	}
	hidden := *prior
	hidden.Lflag &^= unix.ECHO | unix.ECHONL
	hidden.Lflag |= unix.ICANON
	hidden.Iflag |= unix.ICRNL
	if err = unix.IoctlSetTermios(fd, unix.TIOCSETA, &hidden); err != nil {
		return nil, err
	}
	defer func() {
		if restore := unix.IoctlSetTermios(fd, unix.TIOCSETA, prior); restore != nil && err == nil {
			err = restore
		}
	}()
	if _, err = fmt.Fprint(runtimeStderr, "Bridge password (hidden): "); err != nil {
		return nil, err
	}
	buf := make([]byte, 65538)
	n, err := file.Read(buf)
	if err != nil || n == 0 || buf[n-1] != '\n' {
		clear(buf)
		if err == nil {
			err = io.ErrUnexpectedEOF
		}
		return nil, err
	}
	return buf[:n-1], nil
}
