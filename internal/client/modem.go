// Copyright (C) 2026 D-Modem Authors
// SPDX-License-Identifier: AGPL-3.0-only

package client

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

// DialOptions are the settings of Dial.
type DialOptions struct {
	// Init is the AT command lines that prepare the modem, in sequence.
	Init []string
	// Number is the telephone number. If it starts with "AT", Dial sends
	// it as the full dial command.
	Number string
	// Pulse dials with ATDP in place of ATDT.
	Pulse bool
	// CommandTimeout is the time to wait for OK. Default 5 s.
	CommandTimeout time.Duration
	// ConnectTimeout is the time to wait for CONNECT. Default 90 s.
	ConnectTimeout time.Duration
	// Trace, if not nil, receives the text to and from the modem.
	Trace func(dir, text string)
}

// DefaultInit is the default AT command lines. X3 lets the modem dial with
// no dial tone, which is necessary on a SIP line of D-Modem.
var DefaultInit = []string{"ATZ", "ATE0 V1 Q0 X3"}

// Errors of Dial for the final result codes of the modem.
var (
	ErrBusy       = errors.New("BUSY")
	ErrNoCarrier  = errors.New("NO CARRIER")
	ErrNoAnswer   = errors.New("NO ANSWER")
	ErrNoDialtone = errors.New("NO DIALTONE")
	ErrModem      = errors.New("the modem gave ERROR")
	ErrNoResponse = errors.New("no response from the modem")
)

// Retryable gives true if a call can be tried again after err (BUSY, NO
// ANSWER or NO CARRIER).
func Retryable(err error) bool {
	return errors.Is(err, ErrBusy) || errors.Is(err, ErrNoAnswer) || errors.Is(err, ErrNoCarrier)
}

// readUntil reads lines from the modem until a line satisfies match, or
// until the deadline. It gives the line, and the bytes after it that were
// read.
func readUntil(ctx context.Context, l Line, deadline time.Time, trace func(string, string),
	match func(string) bool) (string, []byte, error) {
	stop := context.AfterFunc(ctx, func() { l.SetReadDeadline(time.Now()) })
	defer stop()
	defer l.SetReadDeadline(time.Time{})
	var buf []byte
	chunk := make([]byte, 256)
	for {
		for {
			i := strings.IndexAny(string(buf), "\r\n")
			if i < 0 {
				break
			}
			line := strings.TrimSpace(string(buf[:i]))
			buf = buf[i+1:]
			if line == "" {
				continue
			}
			if trace != nil {
				trace("<", line)
			}
			if match(line) {
				// Remove the LF after the CR of this line.
				if len(buf) > 0 && buf[0] == '\n' {
					buf = buf[1:]
				}
				return line, buf, nil
			}
		}
		l.SetReadDeadline(deadline)
		n, err := l.Read(chunk)
		buf = append(buf, chunk[:n]...)
		if err != nil {
			if ctx.Err() != nil {
				return "", nil, ctx.Err()
			}
			if IsTimeout(err) {
				return "", nil, ErrNoResponse
			}
			return "", nil, err
		}
	}
}

// command sends an AT command line and waits for OK.
func command(ctx context.Context, l Line, cmd string, o DialOptions) error {
	if o.Trace != nil {
		o.Trace(">", cmd)
	}
	if _, err := l.Write([]byte(cmd + "\r")); err != nil {
		return err
	}
	line, _, err := readUntil(ctx, l, time.Now().Add(o.CommandTimeout), o.Trace, func(s string) bool {
		return s == "OK" || s == "ERROR" || s == "0" || s == "4"
	})
	if err != nil {
		return fmt.Errorf("%s: %w", cmd, err)
	}
	if line == "ERROR" || line == "4" {
		return fmt.Errorf("%s: %w", cmd, ErrModem)
	}
	return nil
}

// Dial sends the init commands and the dial command to the modem, then
// waits for CONNECT. It gives the CONNECT line and the bytes after it.
func Dial(ctx context.Context, l Line, o DialOptions) (string, []byte, error) {
	if o.CommandTimeout <= 0 {
		o.CommandTimeout = 5 * time.Second
	}
	if o.ConnectTimeout <= 0 {
		o.ConnectTimeout = 90 * time.Second
	}
	if o.Number == "" {
		return "", nil, errors.New("no telephone number")
	}
	for _, c := range o.Init {
		if c = strings.TrimSpace(c); c == "" {
			continue
		}
		if err := command(ctx, l, c, o); err != nil {
			return "", nil, err
		}
	}
	dial := o.Number
	if !strings.HasPrefix(strings.ToUpper(dial), "AT") {
		if o.Pulse {
			dial = "ATDP" + dial
		} else {
			dial = "ATDT" + dial
		}
	}
	if o.Trace != nil {
		o.Trace(">", dial)
	}
	if _, err := l.Write([]byte(dial + "\r")); err != nil {
		return "", nil, err
	}
	results := map[string]error{
		"BUSY": ErrBusy, "NO CARRIER": ErrNoCarrier, "NO ANSWER": ErrNoAnswer,
		"NO DIALTONE": ErrNoDialtone, "NO DIAL TONE": ErrNoDialtone, "ERROR": ErrModem,
	}
	line, rest, err := readUntil(ctx, l, time.Now().Add(o.ConnectTimeout), o.Trace, func(s string) bool {
		_, final := results[s]
		return final || strings.HasPrefix(s, "CONNECT")
	})
	if err != nil {
		return "", nil, err
	}
	if e, ok := results[line]; ok {
		return "", nil, e
	}
	return line, rest, nil
}

// Hangup ends the call: it drops DTR for one second (on a serial port),
// then sends the escape sequence and ATH0 (for a pty, which has no DTR).
func Hangup(f *os.File, trace func(dir, text string)) {
	dropDTR(f, time.Second)
	time.Sleep(1100 * time.Millisecond)
	if trace != nil {
		trace(">", "+++")
	}
	f.Write([]byte("+++"))
	time.Sleep(1100 * time.Millisecond)
	if trace != nil {
		trace(">", "ATH0")
	}
	f.Write([]byte("ATH0\r"))
	time.Sleep(200 * time.Millisecond)
}
