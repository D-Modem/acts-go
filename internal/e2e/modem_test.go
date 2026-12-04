// Copyright (C) 2026 D-Modem Authors
// SPDX-License-Identifier: AGPL-3.0-only

//go:build linux

// Package e2e tests the client and the server together through a pty that
// acts as the modem, in the same way as /dev/ttyDM0 of dmodemd.
package e2e

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/D-Modem/acts-go/internal/client"
	"github.com/D-Modem/acts-go/internal/server"
	"github.com/D-Modem/acts-go/internal/timecode"
	"golang.org/x/sys/unix"
)

// openPty opens a new pty. It gives the master and the path of the slave.
func openPty(t *testing.T) (*os.File, string) {
	t.Helper()
	m, err := os.OpenFile("/dev/ptmx", os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		t.Skipf("no pty: %v", err)
	}
	if err := unix.IoctlSetPointerInt(int(m.Fd()), unix.TIOCSPTLCK, 0); err != nil {
		t.Fatal(err)
	}
	n, err := unix.IoctlGetInt(int(m.Fd()), unix.TIOCGPTN)
	if err != nil {
		t.Fatal(err)
	}
	return m, fmt.Sprintf("/dev/pts/%d", n)
}

// fakeModem answers AT commands on the master of a pty. When the number
// is dialed, it gives result, and after CONNECT it runs an ACTS session
// on the line until the session ends.
func fakeModem(m *os.File, result string, o server.Options) {
	var line []byte
	b := make([]byte, 1)
	for {
		if _, err := m.Read(b); err != nil {
			return
		}
		if b[0] != '\r' {
			line = append(line, b[0])
			continue
		}
		cmd := strings.ToUpper(strings.TrimSpace(string(line)))
		line = line[:0]
		switch {
		case strings.HasPrefix(cmd, "ATD"):
			m.Write([]byte("\r\n" + result + "\r\n"))
			if strings.HasPrefix(result, "CONNECT") {
				server.Run(context.Background(), m, m, nil, o)
				return
			}
		case strings.HasPrefix(cmd, "AT"):
			m.Write([]byte("\r\nOK\r\n"))
		}
	}
}

// TestDialThroughModem dials the fake modem, receives the time code with
// echoes and hangs up, as acts does with D-Modem.
func TestDialThroughModem(t *testing.T) {
	m, slave := openPty(t)
	defer m.Close()
	o := server.Defaults(timecode.Full)
	o.MaxCall = 10 * time.Second
	o.Rate = 33600
	go fakeModem(m, "CONNECT 33600/ARQ/V34/LAPM/V42BIS", o)

	f, err := client.OpenSerial(slave, 115200)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	ctx := context.Background()
	line, rest, err := client.Dial(ctx, f, client.DialOptions{Init: client.DefaultInit, Number: "13034944774"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(line, "CONNECT 33600") {
		t.Fatalf("connect line %q", line)
	}
	res, err := client.Receive(ctx, f, rest, client.ReceiveOptions{Echo: true, Samples: 2})
	if err != nil {
		t.Fatal(err)
	}
	if res.Marker != timecode.OTMMeasured {
		t.Fatalf("marker %c, want #", res.Marker)
	}
	if res.Offset > 20*time.Millisecond || res.Offset < -20*time.Millisecond {
		t.Fatalf("offset %v", res.Offset)
	}
}

// TestDialBusy checks that BUSY gives ErrBusy, which can be tried again.
func TestDialBusy(t *testing.T) {
	m, slave := openPty(t)
	defer m.Close()
	go fakeModem(m, "BUSY", server.Defaults(timecode.Full))
	f, err := client.OpenSerial(slave, 115200)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	_, _, err = client.Dial(context.Background(), f, client.DialOptions{Init: client.DefaultInit, Number: "5551000"})
	if !errors.Is(err, client.ErrBusy) || !client.Retryable(err) {
		t.Fatalf("got %v, want BUSY", err)
	}
}
