//go:build !windows

package client

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

func isInteractiveTerminal(file *os.File) bool {
	if file == nil {
		return false
	}

	_, err := unix.IoctlGetTermios(int(file.Fd()), unix.TCGETS)
	return err == nil
}

func readPasswordFromTerminal(file *os.File) (string, error) {
	if file == nil {
		return "", errTerminalNotSupported
	}

	fd := int(file.Fd())
	state, err := unix.IoctlGetTermios(fd, unix.TCGETS)
	if err != nil {
		return "", errTerminalNotSupported
	}

	updated := *state
	updated.Lflag &^= unix.ECHO
	if err := unix.IoctlSetTermios(fd, unix.TCSETS, &updated); err != nil {
		return "", err
	}
	defer func() {
		_ = unix.IoctlSetTermios(fd, unix.TCSETS, state)
	}()

	buffer := make([]byte, 1)
	password := make([]byte, 0, 64)

	for {
		n, err := file.Read(buffer)
		if err != nil {
			if errors.Is(err, os.ErrClosed) {
				return "", err
			}
			if len(password) > 0 {
				return string(password), nil
			}
			return "", err
		}
		if n == 0 {
			continue
		}
		if buffer[0] == '\n' {
			break
		}
		if buffer[0] == '\r' {
			continue
		}
		password = append(password, buffer[0])
	}

	return string(password), nil
}
