// Copyright (C) 2026 D-Modem Authors
// SPDX-License-Identifier: AGPL-3.0-only

package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/user"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/D-Modem/acts-go/internal/timecode"
	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

const (
	headerMaxBytes = 4096
	headerMaxLines = 64
)

// Header is the details of a call that app_dmodem sends before the bytes
// of the caller (header = yes), or puts in the environment (mode = exec).
type Header map[string]string

// HeaderFromEnv gives the DMODEM_ variables of the environment.
func HeaderFromEnv() Header {
	h := Header{}
	for _, kv := range os.Environ() {
		k, v, ok := strings.Cut(kv, "=")
		if ok && strings.HasPrefix(k, "DMODEM_") {
			h[k] = v
		}
	}
	return h
}

// Rate gives the lower of the two bit/s values of DMODEM_RATE ("tx/rx"),
// or 0 if the header does not give it.
func (h Header) Rate() int {
	v := h["DMODEM_RATE"]
	if v == "" {
		return 0
	}
	best := 0
	for _, p := range strings.Split(v, "/") {
		n, err := strconv.Atoi(strings.TrimSpace(p))
		if err == nil && n > 0 && (best == 0 || n < best) {
			best = n
		}
	}
	return best
}

// ReadHeader reads the header from a connection: NAME=value lines and an
// empty line. On a unix socket, it also gives the descriptor that came
// with the header (handoff = yes), or nil. It reads one byte at a time, so
// that the bytes after the header stay on the connection.
func ReadHeader(conn net.Conn, timeout time.Duration) (Header, *os.File, error) {
	if timeout > 0 {
		conn.SetReadDeadline(time.Now().Add(timeout))
		defer conn.SetReadDeadline(time.Time{})
	}
	uc, _ := conn.(*net.UnixConn)
	var got *os.File
	fail := func(err error) (Header, *os.File, error) {
		if got != nil {
			got.Close()
		}
		return nil, nil, err
	}
	h := Header{}
	var line []byte
	b := make([]byte, 1)
	oob := make([]byte, unix.CmsgSpace(4*4))
	for total := 0; ; total++ {
		if total > headerMaxBytes {
			return fail(errors.New("header: too long"))
		}
		var n, oobn int
		var err error
		if uc != nil {
			n, oobn, _, _, err = uc.ReadMsgUnix(b, oob)
		} else {
			n, err = conn.Read(b)
		}
		if oobn > 0 {
			fds, perr := rightsIn(oob[:oobn])
			if perr != nil {
				return fail(perr)
			}
			for _, fd := range fds {
				if got != nil {
					unix.Close(fd)
					return fail(errors.New("header: more than one descriptor"))
				}
				unix.CloseOnExec(fd)
				// Non-blocking, so that Close stops a read in progress.
				unix.SetNonblock(fd, true)
				got = os.NewFile(uintptr(fd), "handoff")
			}
		}
		if n == 0 && err != nil {
			return fail(fmt.Errorf("header: %w", err))
		}
		if n == 0 {
			continue
		}
		if b[0] != '\n' {
			line = append(line, b[0])
			continue
		}
		s := strings.TrimSuffix(string(line), "\r")
		line = line[:0]
		if s == "" {
			return h, got, nil
		}
		if len(h) >= headerMaxLines {
			return fail(errors.New("header: too many lines"))
		}
		k, v, ok := strings.Cut(s, "=")
		if !ok {
			return fail(fmt.Errorf("header: no = in %q", s))
		}
		h[strings.ToUpper(strings.TrimSpace(k))] = v
	}
}

// rightsIn gives the descriptors of the SCM_RIGHTS messages in oob.
func rightsIn(oob []byte) ([]int, error) {
	msgs, err := unix.ParseSocketControlMessage(oob)
	if err != nil {
		return nil, err
	}
	var fds []int
	for i := range msgs {
		if f, err := unix.ParseUnixRights(&msgs[i]); err == nil {
			fds = append(fds, f...)
		}
	}
	return fds, nil
}

// MakeRaw puts a terminal in raw mode, so that the echoes of the caller
// come at once and the line discipline does not echo or change bytes. It
// does nothing if fd is not a terminal. It gives a function that puts the
// terminal back.
func MakeRaw(fd int) func() {
	if !term.IsTerminal(fd) {
		return func() {}
	}
	st, err := term.MakeRaw(fd)
	if err != nil {
		return func() {}
	}
	return func() { term.Restore(fd, st) }
}

// ForCall gives the options for a call: the format comes from the rate of
// the call (slow at slowRate bit/s or less).
func ForCall(base Options, h Header, slowRate int) Options {
	o := base
	if r := h.Rate(); r > 0 {
		o.Rate = r
		if r <= slowRate {
			o.Format = timecode.Slow
		}
	}
	return o
}

// Server serves calls that app_dmodem connects to a socket.
type Server struct {
	// Options are the session options for each call.
	Options Options
	// SlowRate: calls at this bit/s or less get the slow format.
	SlowRate int
	// Header: read the header of app_dmodem first (header = yes).
	Header bool
	// HeaderTimeout is the time to wait for the header.
	HeaderTimeout time.Duration
	// MaxSessions is the largest number of calls at the same time. More
	// calls get a busy message. 0 is no limit.
	MaxSessions int
	// Log receives a record of each call. Nil disables the record.
	Log *log.Logger

	mu     sync.Mutex
	active int
	wg     sync.WaitGroup
}

// Serve accepts connections on l and serves each one in its own goroutine
// until ctx ends. Then it waits for the sessions to end.
func (s *Server) Serve(ctx context.Context, l net.Listener) error {
	go func() {
		<-ctx.Done()
		l.Close()
	}()
	defer s.wg.Wait()
	for {
		c, err := l.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				continue
			}
			return err
		}
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			s.handle(ctx, c)
		}()
	}
}

// take reserves a place for a session. It gives false if MaxSessions
// sessions are active.
func (s *Server) take() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.MaxSessions > 0 && s.active >= s.MaxSessions {
		return false
	}
	s.active++
	return true
}

// release frees the place of a session.
func (s *Server) release() {
	s.mu.Lock()
	s.active--
	s.mu.Unlock()
}

// logf writes a record if the server has a log.
func (s *Server) logf(format string, a ...any) {
	if s.Log != nil {
		s.Log.Printf(format, a...)
	}
}

// handle serves one connection: the header, then the session on the
// connection or on the line that came with the header.
func (s *Server) handle(ctx context.Context, c net.Conn) {
	defer c.Close()
	h := Header{}
	var line *os.File
	if s.Header {
		var err error
		h, line, err = ReadHeader(c, s.HeaderTimeout)
		if err != nil {
			s.logf("%s: %v", c.RemoteAddr(), err)
			return
		}
	}
	who := h["DMODEM_CALLERID"]
	if who == "" {
		who = c.RemoteAddr().String()
	}
	if who == "" || who == "@" {
		who = "socket"
	}
	if !s.take() {
		s.logf("call from %s: all lines are busy", who)
		var w io.Writer = c
		if line != nil {
			w = line
		}
		io.WriteString(w, "\r\nALL LINES ARE BUSY. CALL AGAIN LATER.\r\n")
		if line != nil {
			line.Close()
		}
		return
	}
	defer s.release()
	o := ForCall(s.Options, h, s.SlowRate)
	if s.Log != nil {
		o.Log = log.New(s.Log.Writer(), s.Log.Prefix()+"["+who+"] ", s.Log.Flags())
	}
	s.logf("call from %s (rate %s, %s format, handoff %v)", who, h["DMODEM_RATE"], o.Format, line != nil)
	if line == nil {
		Run(ctx, c, c, nil, o)
		return
	}
	// Handoff: the session runs on the line itself. The connection
	// carries the bytes that app_dmodem read before the handoff. When
	// app_dmodem closes the connection, the call is gone.
	defer line.Close()
	restore := MakeRaw(int(line.Fd()))
	defer restore()
	callCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		// The connection closes when the caller is gone.
		io.Copy(io.Discard, c)
		cancel()
	}()
	res := Run(callCtx, line, line, nil, o)
	fmt.Fprintf(c, "BYTES_FROM_CALLER=%d\nBYTES_TO_CALLER=%d\n", res.BytesIn, res.BytesOut)
}

// Listen opens the listener of an address: a path of a unix socket,
// "unix:PATH" or "tcp:HOST:PORT". For a unix socket, it removes an old
// socket file first and sets the mode and the group of the new file.
func Listen(addr string, mode os.FileMode, group string) (net.Listener, error) {
	if rest, ok := strings.CutPrefix(addr, "tcp:"); ok {
		return net.Listen("tcp", rest)
	}
	path := strings.TrimPrefix(addr, "unix:")
	if fi, err := os.Lstat(path); err == nil && fi.Mode()&os.ModeSocket != 0 {
		os.Remove(path)
	}
	l, err := net.Listen("unix", path)
	if err != nil {
		return nil, err
	}
	if mode != 0 {
		if err := os.Chmod(path, mode); err != nil {
			l.Close()
			return nil, err
		}
	}
	if group != "" {
		gid, err := lookupGroup(group)
		if err != nil {
			l.Close()
			return nil, err
		}
		if err := os.Chown(path, -1, gid); err != nil {
			l.Close()
			return nil, err
		}
	}
	return l, nil
}

// lookupGroup gives the group ID of a group name or number.
func lookupGroup(name string) (int, error) {
	if n, err := strconv.Atoi(name); err == nil {
		return n, nil
	}
	g, err := user.LookupGroup(name)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(g.Gid)
}
