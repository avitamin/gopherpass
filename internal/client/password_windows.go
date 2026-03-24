//go:build windows

package client

import (
	"bufio"
	"errors"
	"io"
	"os"
	"strings"

	"golang.org/x/sys/windows"
)

func isInteractiveTerminal(file *os.File) bool {
	if file == nil {
		return false
	}

	var mode uint32
	return windows.GetConsoleMode(windows.Handle(file.Fd()), &mode) == nil
}

func readPasswordFromTerminal(file *os.File) (string, error) {
	if file == nil {
		return "", errTerminalNotSupported
	}

	handle := windows.Handle(file.Fd())
	var originalMode uint32
	if err := windows.GetConsoleMode(handle, &originalMode); err != nil {
		return "", errTerminalNotSupported
	}

	mode := originalMode &^ windows.ENABLE_ECHO_INPUT
	if err := windows.SetConsoleMode(handle, mode); err != nil {
		return "", err
	}
	defer func() {
		_ = windows.SetConsoleMode(handle, originalMode)
	}()

	password, err := bufio.NewReader(file).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}

	return strings.TrimRight(password, "\r\n"), nil
}
