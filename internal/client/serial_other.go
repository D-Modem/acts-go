// Copyright (C) 2026 D-Modem Authors
// SPDX-License-Identifier: AGPL-3.0-only

//go:build !linux

package client

import (
	"fmt"
	"os"
	"syscall"
	"time"

	"golang.org/x/term"
)

// OpenSerial opens a serial port or a pty in raw mode. On this system, the
// speed of the port is not changed.
func OpenSerial(path string, speed int) (*os.File, error) {
	fd, err := syscall.Open(path, syscall.O_RDWR|syscall.O_NOCTTY|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if _, err := term.MakeRaw(fd); err != nil {
		syscall.Close(fd)
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return os.NewFile(uintptr(fd), path), nil
}

// dropDTR does nothing on this system.
func dropDTR(f *os.File, d time.Duration) {}
