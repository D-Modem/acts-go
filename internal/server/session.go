// Copyright (C) 2026 D-Modem Authors
// SPDX-License-Identifier: AGPL-3.0-only

// Package server is the ACTS time service on one line: it sends the time
// code each second, measures the line delay from the echoes of the caller
// and advances the on-time marker by that delay.
package server

import (
	"context"
	"io"
	"log"
	"strings"
	"time"

	"github.com/D-Modem/acts-go/internal/timecode"
)

// Options are the settings of a session.
type Options struct {
	// Format is the format of the time code (Full or Slow).
	Format timecode.Format
	// Label is the label of the time scale (default "UTC(NIST)").
	Label string
	// DUT1 is UT1 - UTC in seconds, in steps of 0.1 s.
	DUT1 float64
	// DST is the rule of the daylight saving time code.
	DST timecode.DSTRule
	// Leap is the table of leap seconds. Nil sends 0 (unless LeapFlag).
	Leap *timecode.LeapTable
	// LeapFlag, if 0 to 2, is sent in place of the flag from Leap. -1
	// uses Leap.
	LeapFlag int
	// NominalAdvance is the advance before the delay is measured (45 ms).
	NominalAdvance time.Duration
	// Echoes is the number of consistent echoes that are necessary to
	// change to the measured advance ('#'). Default 4.
	Echoes int
	// Tolerance is the largest difference between the one-way delays of
	// the echoes that are consistent. Default 10 ms.
	Tolerance time.Duration
	// MaxCall is the longest time of a call. Default 55 s.
	MaxCall time.Duration
	// Title is the lines of text at the start of the call.
	Title []string
	// Help enables the help text when the caller sends '?'.
	Help bool
	// Rate is the bit/s of the line, to send the text of a line in time
	// before its on-time marker. Default 1200.
	Rate int
	// Log, if not nil, receives a record of each echo and of the result.
	Log *log.Logger
}

// DefaultTitle is the default text at the start of the call.
var DefaultTitle = []string{
	"D-Modem Automated Computer Time Service",
	"Telephone Time Service, ACTS format",
}

// Defaults gives the default options for a format.
func Defaults(f timecode.Format) Options {
	return Options{
		Format:         f,
		Label:          timecode.DefaultLabel,
		DST:            timecode.DSTUS,
		LeapFlag:       -1,
		NominalAdvance: time.Duration(timecode.NominalAdvanceMs * float64(time.Millisecond)),
		Echoes:         4,
		Tolerance:      10 * time.Millisecond,
		MaxCall:        55 * time.Second,
		Title:          DefaultTitle,
		Help:           true,
		Rate:           1200,
	}
}

// Result is the record of a session.
type Result struct {
	BytesIn  int64
	BytesOut int64
	// Lines is the number of time code lines sent.
	Lines int
	// Echoes is the number of on-time markers that the caller echoed.
	Echoes int
	// Measured is true if the session changed to the measured advance.
	Measured bool
	// Advance is the advance of the last on-time marker.
	Advance time.Duration
	// End tells why the session ended: "time", "hangup", "write" or
	// "cancel".
	End string
}

// rx is a block of bytes from the caller, with the time it came.
type rx struct {
	data []byte
	at   time.Time
	err  error
}

// session is the state of one call.
type session struct {
	o   Options
	w   io.Writer
	res Result

	advance   time.Duration
	measured  bool
	window    []time.Duration
	otm       byte
	otmSentAt time.Time
	waiting   bool // an echo of the last on-time marker is expected
	help      bool // the caller asked for help
}

// normalize sets the default values of options that are zero.
func (o *Options) normalize() {
	d := Defaults(o.Format)
	if o.Label == "" {
		o.Label = d.Label
	}
	if o.NominalAdvance <= 0 {
		o.NominalAdvance = d.NominalAdvance
	}
	if o.Echoes <= 0 {
		o.Echoes = d.Echoes
	}
	if o.Tolerance <= 0 {
		o.Tolerance = d.Tolerance
	}
	if o.MaxCall <= 0 {
		o.MaxCall = d.MaxCall
	}
	if o.Rate <= 0 {
		o.Rate = d.Rate
	}
}

// Run serves one call: it reads the echoes of the caller from r and writes
// the time code to w until MaxCall, until the caller hangs up (r gives an
// error or end of file) or until ctx ends. initial is bytes of the caller
// that came before (for example after a header); Run examines them for '?'.
// The caller of Run must close r after Run returns, so that the read
// goroutine stops.
func Run(ctx context.Context, r io.Reader, w io.Writer, initial []byte, o Options) Result {
	o.normalize()
	s := &session{o: o, w: w, advance: o.NominalAdvance, otm: timecode.OTMNominal}
	s.res.BytesIn = int64(len(initial))
	s.input(initial, time.Now())

	in := make(chan rx, 16)
	done := make(chan struct{})
	defer close(done)
	go readLoop(r, in, done)

	start := time.Now()
	deadline := start.Add(o.MaxCall)
	if !s.write(s.banner()) {
		return s.finish("write")
	}
	period := time.Duration(o.Format.Period()) * time.Second
	// The first line comes at the first whole second (an even second for
	// the slow format) at least one second after the banner.
	next := start.Add(time.Second).Truncate(time.Second).Add(time.Second)
	if o.Format == timecode.Slow && next.Unix()%2 != 0 {
		next = next.Add(time.Second)
	}
	lead := s.lead(period)
	for next.Before(deadline) {
		// The line uses the advance and the marker at its start, also if
		// an echo changes them while the line goes out.
		code := s.code(next.Unix())
		advance := s.advance
		if end := s.waitUntil(ctx, in, next.Add(-advance-lead)); end != "" {
			return s.finish(end)
		}
		if !s.write("\r\n" + code.Body()) {
			return s.finish("write")
		}
		if end := s.waitUntil(ctx, in, next.Add(-advance)); end != "" {
			return s.finish(end)
		}
		s.closeWindow()
		if !s.write(string(code.OTM)) {
			return s.finish("write")
		}
		s.otmSentAt = time.Now()
		s.waiting = true
		s.res.Lines++
		if s.help {
			s.help = false
			if !s.write(helpText(o.Format)) {
				return s.finish("write")
			}
		}
		next = next.Add(period)
	}
	// Accept the echo of the last on-time marker, then end the call.
	if end := s.waitUntil(ctx, in, time.Now().Add(500*time.Millisecond)); end != "" {
		return s.finish(end)
	}
	s.write("\r\n")
	return s.finish("time")
}

// readLoop sends the bytes from r, with the time they came, to in. It ends
// at the first error, or when done closes.
func readLoop(r io.Reader, in chan<- rx, done <-chan struct{}) {
	defer close(in)
	for {
		buf := make([]byte, 256)
		n, err := r.Read(buf)
		at := time.Now()
		if n > 0 {
			select {
			case in <- rx{data: buf[:n], at: at}:
			case <-done:
				return
			}
		}
		if err != nil {
			select {
			case in <- rx{err: err, at: at}:
			case <-done:
			}
			return
		}
	}
}

// lead gives the time before the on-time marker at which the text of the
// line is sent: the time to send the text at the line rate, and a margin.
func (s *session) lead(period time.Duration) time.Duration {
	chars := len(timecode.New(0, s.o.Format).Body()) + 2
	d := time.Duration(chars*10) * time.Second / time.Duration(s.o.Rate)
	d += 20 * time.Millisecond
	if max := period - 100*time.Millisecond; d > max {
		d = max
	}
	return d
}

// code gives the time code for a second, with the flags and the advance of
// the session.
func (s *session) code(unix int64) timecode.Code {
	c := timecode.New(unix, s.o.Format)
	days := unix / 86400
	c.DST = timecode.DSTCode(days, s.o.DST)
	if s.o.LeapFlag >= 0 && s.o.LeapFlag <= 2 {
		c.Leap = s.o.LeapFlag
	} else {
		c.Leap = s.o.Leap.Flag(days)
	}
	c.DUT1 = s.o.DUT1
	c.AdvanceMs = float64(s.advance) / float64(time.Millisecond)
	c.Label = s.o.Label
	c.OTM = s.otm
	return c
}

// waitUntil processes the bytes of the caller until the time t. It gives
// the reason to end the session, or "" if the session continues.
func (s *session) waitUntil(ctx context.Context, in <-chan rx, t time.Time) string {
	for {
		d := time.Until(t)
		if d <= 0 {
			return ""
		}
		timer := time.NewTimer(d)
		select {
		case <-ctx.Done():
			timer.Stop()
			return "cancel"
		case <-timer.C:
			return ""
		case m, ok := <-in:
			timer.Stop()
			if !ok || m.err != nil {
				return "hangup"
			}
			s.res.BytesIn += int64(len(m.data))
			s.input(m.data, m.at)
		}
	}
}

// input processes bytes from the caller: echoes of the on-time marker and
// requests for help.
func (s *session) input(data []byte, at time.Time) {
	for _, b := range data {
		switch {
		case timecode.IsOTM(b) && s.waiting:
			s.waiting = false
			s.echo(at.Sub(s.otmSentAt))
		case b == '?' && s.o.Help:
			s.help = true
		}
	}
}

// echo records the round trip time of one echo. If the last Echoes one-way
// delays agree within Tolerance, the advance becomes their mean and the
// on-time marker becomes '#'.
func (s *session) echo(rtt time.Duration) {
	s.res.Echoes++
	oneWay := rtt / 2
	s.window = append(s.window, oneWay)
	if len(s.window) > s.o.Echoes {
		s.window = s.window[len(s.window)-s.o.Echoes:]
	}
	if s.o.Log != nil {
		s.o.Log.Printf("echo: round trip %.1f ms, one way %.1f ms", ms(rtt), ms(oneWay))
	}
	if len(s.window) < s.o.Echoes {
		return
	}
	lo, hi, sum := s.window[0], s.window[0], time.Duration(0)
	for _, d := range s.window {
		lo = min(lo, d)
		hi = max(hi, d)
		sum += d
	}
	if hi-lo > s.o.Tolerance {
		return
	}
	s.advance = sum / time.Duration(len(s.window))
	if s.advance > 999*time.Millisecond {
		s.advance = 999 * time.Millisecond
	}
	if !s.measured && s.o.Log != nil {
		s.o.Log.Printf("delay measured: advance %.1f ms", ms(s.advance))
	}
	s.measured = true
	s.otm = timecode.OTMMeasured
}

// closeWindow is called before each on-time marker. If the caller did not
// echo the last marker, the echoes are not consecutive and the window
// starts again.
func (s *session) closeWindow() {
	if s.waiting {
		s.window = s.window[:0]
		s.waiting = false
	}
}

// write sends text to the caller and counts the bytes. It gives false if
// the write fails.
func (s *session) write(text string) bool {
	n, err := io.WriteString(s.w, text)
	s.res.BytesOut += int64(n)
	return err == nil
}

// finish completes the result of the session.
func (s *session) finish(end string) Result {
	s.res.End = end
	s.res.Measured = s.measured
	s.res.Advance = s.advance
	if s.o.Log != nil {
		s.o.Log.Printf("end (%s): %d lines, %d echoes, advance %.1f ms, measured %v, %d bytes in, %d bytes out",
			end, s.res.Lines, s.res.Echoes, ms(s.advance), s.measured, s.res.BytesIn, s.res.BytesOut)
	}
	return s.res
}

// ms gives a duration in milliseconds.
func ms(d time.Duration) float64 {
	return float64(d) / float64(time.Millisecond)
}

// banner gives the text at the start of the call: the title, the help
// prompt and the headings of the columns.
func (s *session) banner() string {
	var b strings.Builder
	b.WriteString("\r\n")
	for _, l := range s.o.Title {
		b.WriteString(l)
		b.WriteString("\r\n")
	}
	if s.o.Help {
		b.WriteString("Enter question mark \"?\" for HELP\r\n")
	}
	b.WriteString(headings(s.o.Format))
	return b.String()
}

// headings gives the two lines of column headings for a format. The
// headings align with the fields of the lines.
func headings(f timecode.Format) string {
	if f == timecode.Slow {
		return "                  D  L\r\n" +
			"YR MO DA HH MM SS ST S msADV           OTM\r\n"
	}
	return "                        D  L D\r\n" +
		"MJD   YR MO DA HH MM SS ST S UT1 msADV           OTM\r\n"
}

// helpText gives the help text for a format.
func helpText(f timecode.Format) string {
	lines := []string{
		"",
		"HELP",
		"MJD       Modified Julian Date.",
		"YR-MO-DA  Date (UTC).",
		"HH:MM:SS  Time (UTC). The time is correct when the OTM comes.",
		"ST        00 = standard time. 50 = daylight saving time.",
		"          99-51: days to the change to daylight saving time.",
		"          49-01: days to the change to standard time.",
		"L         Leap second at the end of this month: 0 none, 1 add, 2 delete.",
		"UT1       UT1 - UTC, in steps of 0.1 s.",
		"msADV     The OTM goes out this number of milliseconds early.",
		"OTM       On-time marker. * = nominal advance.",
		"          Echo the OTM to measure the line delay. # = measured advance.",
	}
	if f == timecode.Slow {
		lines = append(lines, "At 300 bit/s, a line comes each 2 seconds, without MJD and UT1.")
	}
	return strings.Join(lines, "\r\n") + "\r\n"
}
