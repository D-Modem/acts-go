// Copyright (C) 2026 D-Modem Authors
// SPDX-License-Identifier: AGPL-3.0-only

// Package client is the caller of an ACTS time service: it dials, reads the
// time code, echoes the on-time markers and finds the offset of the local
// clock.
package client

import (
	"context"
	"errors"
	"io"
	"os"
	"sort"
	"time"

	"github.com/D-Modem/acts-go/internal/timecode"
)

// Line is a connection to the time service: a serial port, a pty or a
// socket. SetReadDeadline must stop a read in progress.
type Line interface {
	io.ReadWriter
	SetReadDeadline(t time.Time) error
}

// ReceiveOptions are the settings of Receive.
type ReceiveOptions struct {
	// Echo sends each on-time marker back, so that the service measures
	// the line delay and sends '#'.
	Echo bool
	// Samples is the number of good lines with the '#' marker to collect
	// (or with the '*' marker if Echo is false). Default 6.
	Samples int
	// MaxLines is the largest number of lines to read. Default 40.
	MaxLines int
	// FirstTimeout is the time to wait for the first line. Default 20 s.
	FirstTimeout time.Duration
	// Timeout is the time to wait for each next line. Default 5 s.
	Timeout time.Duration
	// Lines, if not nil, receives each line of the time code.
	Lines func(line string, local time.Time)
	// Now gives the local time. Default time.Now.
	Now func() time.Time
}

// Sample is one good line of the time code and the local time at which its
// on-time marker came.
type Sample struct {
	Code  timecode.Code
	Local time.Time
	// Offset is the time of the service minus the local time.
	Offset time.Duration
}

// Result is the result of Receive.
type Result struct {
	// Samples is the good lines: each one is one period after the line
	// before it.
	Samples []Sample
	// Lines is the number of lines of the time code that came.
	Lines int
	// Offset is the median offset of the samples with the best marker:
	// the time of the service minus the local time. A positive offset
	// means that the local clock is slow.
	Offset time.Duration
	// Marker is the marker of the samples in Offset ('#' or '*').
	Marker byte
	// Used is the number of samples in Offset.
	Used int
}

// ErrNoTimeCode is the error of Receive if no good line came.
var ErrNoTimeCode = errors.New("no time code came from the service")

// normalize sets the default values of options that are zero.
func (o *ReceiveOptions) normalize() {
	if o.Samples <= 0 {
		o.Samples = 6
	}
	if o.MaxLines <= 0 {
		o.MaxLines = 40
	}
	if o.FirstTimeout <= 0 {
		o.FirstTimeout = 20 * time.Second
	}
	if o.Timeout <= 0 {
		o.Timeout = 5 * time.Second
	}
	if o.Now == nil {
		o.Now = time.Now
	}
}

// Receive reads the time code from the line until it has enough samples,
// until MaxLines lines, until the service hangs up or a timeout occurs, or
// until ctx ends. initial is bytes that came before (for example after
// CONNECT). It gives an error only if there is no sample.
func Receive(ctx context.Context, l Line, initial []byte, o ReceiveOptions) (Result, error) {
	o.normalize()
	var res Result
	var buf []byte
	var prev *timecode.Code
	measured := 0
	stop := context.AfterFunc(ctx, func() { l.SetReadDeadline(time.Now()) })
	defer stop()
	defer l.SetReadDeadline(time.Time{})

	process := func(data []byte, at time.Time) (done bool) {
		for _, b := range data {
			if b == '\n' || len(buf) > 200 {
				buf = buf[:0]
				continue
			}
			buf = append(buf, b)
			if !timecode.IsOTM(b) {
				continue
			}
			code, err := timecode.Parse(string(buf))
			buf = buf[:0]
			if err != nil {
				continue
			}
			if o.Echo {
				l.Write([]byte{b})
			}
			res.Lines++
			if o.Lines != nil {
				o.Lines(code.String(), at)
			}
			if prev != nil && code.Unix() == prev.Unix()+int64(code.Format.Period()) {
				service := time.Unix(code.Unix(), 0)
				res.Samples = append(res.Samples, Sample{Code: code, Local: at, Offset: service.Sub(at)})
				if code.OTM == timecode.OTMMeasured || !o.Echo {
					measured++
				}
			}
			c := code
			prev = &c
			if measured >= o.Samples || res.Lines >= o.MaxLines {
				return true
			}
		}
		return false
	}

	done := process(initial, o.Now())
	chunk := make([]byte, 256)
	for !done {
		wait := o.Timeout
		if res.Lines == 0 {
			wait = o.FirstTimeout
		}
		l.SetReadDeadline(time.Now().Add(wait))
		n, err := l.Read(chunk)
		at := o.Now()
		if n > 0 {
			done = process(chunk[:n], at)
		}
		if err != nil {
			break
		}
	}
	if len(res.Samples) == 0 {
		if ctx.Err() != nil {
			return res, ctx.Err()
		}
		return res, ErrNoTimeCode
	}
	res.Offset, res.Marker, res.Used = best(res.Samples)
	return res, nil
}

// best gives the median offset of the samples with the '#' marker, or of
// all samples if no sample has '#'.
func best(samples []Sample) (time.Duration, byte, int) {
	var use []time.Duration
	for _, s := range samples {
		if s.Code.OTM == timecode.OTMMeasured {
			use = append(use, s.Offset)
		}
	}
	marker := byte(timecode.OTMMeasured)
	if len(use) == 0 {
		marker = timecode.OTMNominal
		for _, s := range samples {
			use = append(use, s.Offset)
		}
	}
	sort.Slice(use, func(i, j int) bool { return use[i] < use[j] })
	n := len(use)
	med := use[n/2]
	if n%2 == 0 {
		med = (use[n/2-1] + use[n/2]) / 2
	}
	return med, marker, n
}

// IsTimeout gives true if err is a read timeout.
func IsTimeout(err error) bool {
	return errors.Is(err, os.ErrDeadlineExceeded)
}
