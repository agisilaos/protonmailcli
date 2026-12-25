package app

import (
	"fmt"
	"io"
	"os"
	"os/signal"

	"golang.org/x/sys/unix"
)

// In canonical mode Ctrl-D can return zero bytes without a syscall error.
// Read a complete line and treat that response as EOF, never as a retry.
func (a App) readHiddenPassword(file *os.File) (password []byte, err error) {
	fd := int(file.Fd())
	prior, err := unix.IoctlGetTermios(fd, unix.TIOCGETA)
	if err != nil {
		return nil, err
	}
	interrupted := make(chan os.Signal, 1)
	signal.Notify(interrupted, os.Interrupt, unix.SIGTERM, unix.SIGHUP, unix.SIGQUIT, unix.SIGTSTP)
	defer signal.Stop(interrupted)
	hidden := *prior
	hidden.Lflag &^= unix.ECHO | unix.ECHONL
	hidden.Lflag |= unix.ICANON
	hidden.Iflag |= unix.ICRNL
	if err = unix.IoctlSetTermios(fd, unix.TIOCSETA, &hidden); err != nil {
		return nil, err
	}
	defer func() {
		request := uint(unix.TIOCSETA)
		if err != nil {
			request = unix.TIOCSETAF
		}
		if restore := unix.IoctlSetTermios(fd, request, prior); restore != nil {
			err = restore
		}
	}()
	if _, err = fmt.Fprint(a.Stderr, "Bridge password (hidden): "); err != nil {
		return nil, err
	}
	flags, err := unix.FcntlInt(uintptr(fd), unix.F_GETFL, 0)
	if err != nil {
		return nil, err
	}
	if flags&unix.O_NONBLOCK == 0 {
		if _, err = unix.FcntlInt(uintptr(fd), unix.F_SETFL, flags|unix.O_NONBLOCK); err != nil {
			return nil, err
		}
		defer func() {
			if _, restore := unix.FcntlInt(uintptr(fd), unix.F_SETFL, flags); restore != nil {
				err = restore
			}
		}()
	}
	buf := make([]byte, 65538)
	// Poll so a signal can cancel the read even if the kernel restarts it.
	fds := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}
	for {
		n, pollErr := unix.Poll(fds, 50)
		select {
		case <-interrupted:
			return nil, fmt.Errorf("password entry interrupted")
		default:
		}
		if pollErr == unix.EINTR {
			continue
		}
		if pollErr != nil {
			return nil, pollErr
		}
		if n == 0 {
			continue
		}
		n, err = unix.Read(fd, buf)
		if err == unix.EINTR || err == unix.EAGAIN {
			continue
		}
		if err != nil || n == 0 || buf[n-1] != '\n' {
			clear(buf)
			if err == nil {
				err = io.ErrUnexpectedEOF
			}
			return nil, err
		}
		return buf[:n-1], nil
	}
}
