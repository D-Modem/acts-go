// Copyright (C) 2026 D-Modem Authors
// SPDX-License-Identifier: AGPL-3.0-only

//go:build linux

package client

import (
	"fmt"
	"os"
	"time"

	"golang.org/x/sys/unix"
)

// speeds maps bit/s to the termios speed constants.
var speeds = map[int]uint32{
	300: unix.B300, 1200: unix.B1200, 2400: unix.B2400, 4800: unix.B4800,
	9600: unix.B9600, 19200: unix.B19200, 38400: unix.B38400, 57600: unix.B57600,
	115200: unix.B115200, 230400: unix.B230400, 460800: unix.B460800,
}

// OpenSerial opens a serial port or the pty of dmodemd (for example
// /dev/ttyDM0), in raw mode at the given bit/s, with 8 data bits, no
// parity and 1 stop bit. The file is non-blocking, so that read deadlines
// operate.
func OpenSerial(path string, speed int) (*os.File, error) {
	fd, err := unix.Open(path, unix.O_RDWR|unix.O_NOCTTY|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	t, err := unix.IoctlGetTermios(fd, unix.TCGETS)
	if err != nil {
		unix.Close(fd)
		return nil, fmt.Errorf("%s: not a terminal: %w", path, err)
	}
	t.Iflag &^= unix.IGNBRK | unix.BRKINT | unix.PARMRK | unix.ISTRIP | unix.INLCR | unix.IGNCR | unix.ICRNL | unix.IXON | unix.IXOFF
	t.Oflag &^= unix.OPOST
	t.Lflag &^= unix.ECHO | unix.ECHONL | unix.ICANON | unix.ISIG | unix.IEXTEN
	t.Cflag &^= unix.CSIZE | unix.PARENB | unix.CSTOPB | unix.CRTSCTS
	t.Cflag |= unix.CS8 | unix.CREAD | unix.CLOCAL | unix.HUPCL
	t.Cc[unix.VMIN] = 1
	t.Cc[unix.VTIME] = 0
	if sp, ok := speeds[speed]; ok {
		t.Cflag &^= unix.CBAUD
		t.Cflag |= sp
		t.Ispeed = sp
		t.Ospeed = sp
	} else if speed != 0 {
		unix.Close(fd)
		return nil, fmt.Errorf("%s: %d bit/s is not a supported speed", path, speed)
	}
	if err := unix.IoctlSetTermios(fd, unix.TCSETS, t); err != nil {
		unix.Close(fd)
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return os.NewFile(uintptr(fd), path), nil
}

// dropDTR drops DTR for the time d, if the port has DTR. A pty has no DTR,
// and then dropDTR does nothing.
func dropDTR(f *os.File, d time.Duration) {
	fd := int(f.Fd())
	if err := unix.IoctlSetPointerInt(fd, unix.TIOCMBIC, unix.TIOCM_DTR); err != nil {
		return
	}
	time.Sleep(d)
	unix.IoctlSetPointerInt(fd, unix.TIOCMBIS, unix.TIOCM_DTR)
}
