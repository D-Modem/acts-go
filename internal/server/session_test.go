// Copyright (C) 2026 D-Modem Authors
// SPDX-License-Identifier: AGPL-3.0-only

package server

import (
	"context"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/D-Modem/acts-go/internal/client"
	"github.com/D-Modem/acts-go/internal/timecode"
	"golang.org/x/sys/unix"
)

// socketPair gives the two ends of a connected unix stream socket pair.
func socketPair(t *testing.T) (*net.UnixConn, *net.UnixConn) {
	t.Helper()
	fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	conn := func(fd int) *net.UnixConn {
		f := os.NewFile(uintptr(fd), "pair")
		defer f.Close()
		c, err := net.FileConn(f)
		if err != nil {
			t.Fatal(err)
		}
		return c.(*net.UnixConn)
	}
	return conn(fds[0]), conn(fds[1])
}

// within fails the test if the offset is not within limit of zero.
func within(t *testing.T, res client.Result, limit time.Duration) {
	t.Helper()
	off := res.Offset
	if off < 0 {
		off = -off
	}
	if off > limit {
		t.Fatalf("offset %v, more than %v", res.Offset, limit)
	}
}

// TestSessionEchoMeasured runs a session with a client that echoes. The
// session must change to '#' and the client must find an offset near 0.
func TestSessionEchoMeasured(t *testing.T) {
	t.Parallel()
	a, b := socketPair(t)
	defer b.Close()
	o := Defaults(timecode.Full)
	o.MaxCall = 9 * time.Second
	o.Rate = 33600
	done := make(chan Result, 1)
	go func() {
		done <- Run(context.Background(), a, a, nil, o)
		a.Close()
	}()
	res, err := client.Receive(context.Background(), b, nil, client.ReceiveOptions{Echo: true, Samples: 2, MaxLines: 9})
	if err != nil {
		t.Fatal(err)
	}
	if res.Marker != timecode.OTMMeasured {
		t.Fatalf("marker %c, want #", res.Marker)
	}
	within(t, res, 20*time.Millisecond)
	b.Close()
	sr := <-done
	if !sr.Measured || sr.Echoes < 4 || sr.End != "hangup" {
		t.Fatalf("server result %+v", sr)
	}
}

// TestSessionNoEcho runs a session with a client that does not echo. The
// marker stays '*' and the advance stays 45 ms.
func TestSessionNoEcho(t *testing.T) {
	t.Parallel()
	a, b := socketPair(t)
	defer b.Close()
	o := Defaults(timecode.Full)
	o.MaxCall = 4 * time.Second
	done := make(chan Result, 1)
	go func() {
		done <- Run(context.Background(), a, a, nil, o)
		a.Close()
	}()
	res, err := client.Receive(context.Background(), b, nil, client.ReceiveOptions{Echo: false, Samples: 10})
	if err != nil {
		t.Fatal(err)
	}
	if res.Marker != timecode.OTMNominal {
		t.Fatalf("marker %c, want *", res.Marker)
	}
	// The marker goes out 45 ms early and the line has almost no delay.
	if res.Offset < 30*time.Millisecond || res.Offset > 60*time.Millisecond {
		t.Fatalf("offset %v, want about 45 ms", res.Offset)
	}
	sr := <-done
	if sr.Measured || sr.End != "time" || sr.Lines < 2 {
		t.Fatalf("server result %+v", sr)
	}
}

// TestSessionSlow runs a session in the slow format: lines each 2 seconds.
func TestSessionSlow(t *testing.T) {
	t.Parallel()
	a, b := socketPair(t)
	defer b.Close()
	o := ForCall(Defaults(timecode.Full), Header{"DMODEM_RATE": "300/300"}, 300)
	if o.Format != timecode.Slow || o.Rate != 300 {
		t.Fatalf("ForCall gave %v at %d bit/s", o.Format, o.Rate)
	}
	o.MaxCall = 7 * time.Second
	go func() {
		Run(context.Background(), a, a, nil, o)
		a.Close()
	}()
	res, err := client.Receive(context.Background(), b, nil, client.ReceiveOptions{Echo: true, Samples: 10})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range res.Samples {
		if s.Code.Format != timecode.Slow || s.Code.Second%2 != 0 {
			t.Fatalf("sample %v", s.Code)
		}
	}
	within(t, res, 100*time.Millisecond)
}

// TestSessionHelp checks that '?' gives the help text.
func TestSessionHelp(t *testing.T) {
	t.Parallel()
	a, b := socketPair(t)
	defer b.Close()
	o := Defaults(timecode.Full)
	o.MaxCall = 3 * time.Second
	go func() {
		Run(context.Background(), a, a, []byte("?"), o)
		a.Close()
	}()
	var all strings.Builder
	buf := make([]byte, 512)
	b.SetReadDeadline(time.Now().Add(6 * time.Second))
	for {
		n, err := b.Read(buf)
		all.Write(buf[:n])
		if err != nil {
			break
		}
	}
	text := all.String()
	if !strings.Contains(text, "HELP\r\n") || !strings.Contains(text, "msADV     The OTM") {
		t.Fatalf("no help text in %q", text)
	}
	if !strings.Contains(text, DefaultTitle[0]) {
		t.Fatalf("no title in %q", text)
	}
}

// TestHeaderRate checks the rate of DMODEM_RATE.
func TestHeaderRate(t *testing.T) {
	cases := map[string]int{"": 0, "33600/31200": 31200, "1200": 1200, "x/300": 300}
	for v, want := range cases {
		if got := (Header{"DMODEM_RATE": v}).Rate(); got != want {
			t.Errorf("%q: %d, want %d", v, got, want)
		}
	}
}
