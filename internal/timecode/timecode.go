// Copyright (C) 2026 D-Modem Authors
// SPDX-License-Identifier: AGPL-3.0-only

package timecode

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Format is one of the two formats of the time code.
type Format int

const (
	// Full is the format at 1200 bit/s and faster: one line each second,
	// with the MJD and DUT1.
	Full Format = iota
	// Slow is the format at 300 bit/s: one line each two seconds, without
	// the MJD and DUT1.
	Slow
)

// Period gives the seconds between two lines of a format.
func (f Format) Period() int {
	if f == Slow {
		return 2
	}
	return 1
}

// String gives the name of a format.
func (f Format) String() string {
	if f == Slow {
		return "slow"
	}
	return "full"
}

const (
	// OTMNominal is the on-time marker before the line delay is measured.
	OTMNominal = '*'
	// OTMMeasured is the on-time marker after the line delay is measured.
	OTMMeasured = '#'
	// DefaultLabel is the label of the time scale. Clients expect it.
	DefaultLabel = "UTC(NIST)"
	// NominalAdvanceMs is the advance of the on-time marker before the
	// line delay is measured, in milliseconds.
	NominalAdvanceMs = 45.0
)

// Code is the fields of one line of the time code.
type Code struct {
	MJD       int64
	Year      int // Full year. The line has two digits.
	Month     int
	Day       int
	Hour      int
	Minute    int
	Second    int
	DST       int     // Daylight saving time code, 00 to 99.
	Leap      int     // Leap second flag: 0, 1 or 2.
	DUT1      float64 // UT1 - UTC, in seconds, in steps of 0.1 s.
	AdvanceMs float64 // msADV.
	Label     string
	OTM       byte
	Format    Format
}

// New gives the fields of a time code for a Unix time (UTC seconds), with
// the nominal advance, the default label and the nominal on-time marker.
func New(unixSeconds int64, f Format) Code {
	days := unixSeconds / 86400
	sod := unixSeconds % 86400
	if sod < 0 {
		sod += 86400
		days--
	}
	y, m, d := CivilFromDays(days)
	return Code{
		MJD:       days + MJDOfUnixEpoch,
		Year:      y,
		Month:     m,
		Day:       d,
		Hour:      int(sod / 3600),
		Minute:    int(sod / 60 % 60),
		Second:    int(sod % 60),
		AdvanceMs: NominalAdvanceMs,
		Label:     DefaultLabel,
		OTM:       OTMNominal,
		Format:    f,
	}
}

// Unix gives the Unix time (UTC seconds) of the fields of a time code.
func (c Code) Unix() int64 {
	days := c.MJD - MJDOfUnixEpoch
	if c.Format == Slow {
		days = DaysFromCivil(c.Year, c.Month, c.Day)
	}
	return days*86400 + int64(c.Hour)*3600 + int64(c.Minute)*60 + int64(c.Second)
}

// formatDUT1 gives the DUT1 field: a sign, a point and one digit ("+.3").
func formatDUT1(v float64) string {
	tenths := int(math.Round(math.Abs(v) * 10))
	if tenths > 9 {
		tenths = 9
	}
	sign := "+"
	if v < 0 && tenths != 0 {
		sign = "-"
	}
	return fmt.Sprintf("%s.%d", sign, tenths)
}

// formatAdvance gives the msADV field with five characters ("045.0").
func formatAdvance(ms float64) string {
	ms = math.Max(0, math.Min(999.9, ms))
	return fmt.Sprintf("%05.1f", ms)
}

// Body gives the text of a line without the on-time marker. The text ends
// with a space, so that the on-time marker comes next.
func (c Code) Body() string {
	label := c.Label
	if label == "" {
		label = DefaultLabel
	}
	if c.Format == Slow {
		return fmt.Sprintf("%02d-%02d-%02d %02d:%02d:%02d %02d %d %s %s ",
			c.Year%100, c.Month, c.Day, c.Hour, c.Minute, c.Second,
			c.DST, c.Leap, formatAdvance(c.AdvanceMs), label)
	}
	return fmt.Sprintf("%05d %02d-%02d-%02d %02d:%02d:%02d %02d %d %s %s %s ",
		c.MJD, c.Year%100, c.Month, c.Day, c.Hour, c.Minute, c.Second,
		c.DST, c.Leap, formatDUT1(c.DUT1), formatAdvance(c.AdvanceMs), label)
}

// String gives the full text of a line, with the on-time marker.
func (c Code) String() string {
	otm := c.OTM
	if otm == 0 {
		otm = OTMNominal
	}
	return c.Body() + string(otm)
}

// ErrNotTimeCode is the error of Parse for text that is not a time code.
var ErrNotTimeCode = errors.New("not an ACTS time code")

// IsOTM gives true if b is an on-time marker.
func IsOTM(b byte) bool {
	return b == OTMNominal || b == OTMMeasured
}

// digits gives the value of s if s has only decimal digits and is not empty.
func digits(s string) (int, bool) {
	if s == "" {
		return 0, false
	}
	v := 0
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
		v = v*10 + int(s[i]-'0')
	}
	return v, true
}

// triplet parses three two-digit numbers with a separator ("88-03-02",
// "21:39:15").
func triplet(s string, sep byte) (a, b, c int, ok bool) {
	if len(s) != 8 || s[2] != sep || s[5] != sep {
		return 0, 0, 0, false
	}
	var ok1, ok2, ok3 bool
	a, ok1 = digits(s[0:2])
	b, ok2 = digits(s[3:5])
	c, ok3 = digits(s[6:8])
	return a, b, c, ok1 && ok2 && ok3
}

// fullYear gives the full year of a two-digit year. ACTS started in 1988,
// thus 88 to 99 are 1988 to 1999 and 00 to 87 are 2000 to 2087.
func fullYear(yy int) int {
	if yy >= 88 {
		return 1900 + yy
	}
	return 2000 + yy
}

// Parse parses one line of the time code. The line must end with the
// on-time marker ('*' or '#'), and CR or LF after it are ignored. Text
// before the date (for example CR, LF or line noise) is ignored. In the full
// format, the MJD and the date must agree.
func Parse(line string) (Code, error) {
	line = strings.TrimRight(line, "\r\n")
	if line == "" || !IsOTM(line[len(line)-1]) {
		return Code{}, ErrNotTimeCode
	}
	words := strings.Fields(line[:len(line)-1])
	at := -1
	for i, w := range words {
		if len(w) > 8 {
			w = w[len(w)-8:]
		}
		if _, _, _, ok := triplet(w, '-'); ok {
			at = i
			words[i] = w
			break
		}
	}
	if at < 0 {
		return Code{}, ErrNotTimeCode
	}
	var c Code
	yy, mo, dd, _ := triplet(words[at], '-')
	c.Year, c.Month, c.Day = fullYear(yy), mo, dd
	if c.Month < 1 || c.Month > 12 || c.Day < 1 || c.Day > DaysInMonth(c.Year, c.Month) {
		return Code{}, ErrNotTimeCode
	}
	mjd, hasMJD := 0, false
	if at >= 1 && len(words[at-1]) == 5 {
		mjd, hasMJD = digits(words[at-1])
	}
	rest := words[at+1:]
	switch {
	case hasMJD && len(rest) == 6:
		c.Format = Full
	case len(rest) == 5:
		c.Format = Slow
	default:
		return Code{}, ErrNotTimeCode
	}
	var ok bool
	if c.Hour, c.Minute, c.Second, ok = triplet(rest[0], ':'); !ok || c.Hour > 23 || c.Minute > 59 || c.Second > 60 {
		return Code{}, ErrNotTimeCode
	}
	if len(rest[1]) != 2 || len(rest[2]) != 1 {
		return Code{}, ErrNotTimeCode
	}
	var ok1, ok2 bool
	c.DST, ok1 = digits(rest[1])
	c.Leap, ok2 = digits(rest[2])
	if !ok1 || !ok2 {
		return Code{}, ErrNotTimeCode
	}
	i := 3
	if c.Format == Full {
		v, err := strconv.ParseFloat(rest[i], 64)
		if err != nil {
			return Code{}, ErrNotTimeCode
		}
		c.DUT1 = v
		i++
	}
	v, err := strconv.ParseFloat(rest[i], 64)
	if err != nil {
		return Code{}, ErrNotTimeCode
	}
	c.AdvanceMs = v
	c.Label = rest[i+1]
	c.OTM = line[len(line)-1]
	days := DaysFromCivil(c.Year, c.Month, c.Day)
	if c.Format == Full {
		c.MJD = int64(mjd)
		if days+MJDOfUnixEpoch != c.MJD {
			return Code{}, ErrNotTimeCode
		}
	} else {
		c.MJD = days + MJDOfUnixEpoch
	}
	return c, nil
}
