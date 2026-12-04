// Copyright (C) 2026 D-Modem Authors
// SPDX-License-Identifier: AGPL-3.0-only

package server

import (
	"bufio"
	"context"
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/D-Modem/acts-go/internal/client"
	"github.com/D-Modem/acts-go/internal/timecode"
	"golang.org/x/sys/unix"
)

// startServer starts a Server on a unix socket in a temporary directory.
// It gives the path of the socket.
func startServer(t *testing.T, s *Server) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "actsd.sock")
	l, err := Listen("unix:"+path, 0o600, "")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		s.Serve(ctx, l)
		close(done)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
	return path
}

// TestServeHeader connects as app_dmodem does with mode = unix and
// header = yes, then reads the time code from the connection.
func TestServeHeader(t *testing.T) {
	t.Parallel()
	o := Defaults(timecode.Full)
	o.MaxCall = 8 * time.Second
	path := startServer(t, &Server{Options: o, SlowRate: 300, Header: true, HeaderTimeout: 5 * time.Second})
	c, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.Write([]byte("DMODEM_CHANNEL=SIP/test\nDMODEM_RATE=33600/33600\nDMODEM_CALLERID=5551234\n\n"))
	res, err := client.Receive(context.Background(), c.(*net.UnixConn), nil,
		client.ReceiveOptions{Echo: true, Samples: 2, MaxLines: 8})
	if err != nil {
		t.Fatal(err)
	}
	if res.Marker != timecode.OTMMeasured {
		t.Fatalf("marker %c", res.Marker)
	}
	within(t, res, 20*time.Millisecond)
}

// TestServeHandoff gives the server a line with the header (handoff = yes,
// SCM_RIGHTS), as app_dmodem does. The time code must come on the line,
// and the counts of bytes must come on the connection at the end.
func TestServeHandoff(t *testing.T) {
	t.Parallel()
	o := Defaults(timecode.Full)
	o.MaxCall = 30 * time.Second
	path := startServer(t, &Server{Options: o, SlowRate: 300, Header: true, HeaderTimeout: 5 * time.Second})
	ours, theirs := socketPair(t)
	defer ours.Close()
	c, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	f, err := theirs.File()
	if err != nil {
		t.Fatal(err)
	}
	theirs.Close()
	hdr := []byte("DMODEM_RATE=26400/26400\nDMODEM_CALLERID=5550000\n\n")
	if _, _, err := c.(*net.UnixConn).WriteMsgUnix(hdr, unix.UnixRights(int(f.Fd())), nil); err != nil {
		t.Fatal(err)
	}
	f.Close()
	res, err := client.Receive(context.Background(), ours, nil, client.ReceiveOptions{Echo: true, Samples: 2})
	if err != nil {
		t.Fatal(err)
	}
	if res.Marker != timecode.OTMMeasured {
		t.Fatalf("marker %c", res.Marker)
	}
	// The caller hangs up: the session ends and the server tells the bytes.
	ours.Close()
	c.SetReadDeadline(time.Now().Add(5 * time.Second))
	var lines []string
	sc := bufio.NewScanner(c)
	for sc.Scan() {
		lines = append(lines, sc.Text())
	}
	got := strings.Join(lines, " ")
	if !strings.Contains(got, "BYTES_FROM_CALLER=") || !strings.Contains(got, "BYTES_TO_CALLER=") {
		t.Fatalf("connection gave %q", got)
	}
}

// TestServeBusy checks that a call over MaxSessions gets the busy message.
func TestServeBusy(t *testing.T) {
	t.Parallel()
	o := Defaults(timecode.Full)
	o.MaxCall = 5 * time.Second
	path := startServer(t, &Server{Options: o, MaxSessions: 1})
	first, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	first.SetReadDeadline(time.Now().Add(3 * time.Second))
	if _, err := first.Read(make([]byte, 16)); err != nil {
		t.Fatal(err)
	}
	second, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	second.SetReadDeadline(time.Now().Add(3 * time.Second))
	buf := make([]byte, 128)
	n, _ := second.Read(buf)
	if !strings.Contains(string(buf[:n]), "BUSY") {
		t.Fatalf("second call got %q", buf[:n])
	}
}
