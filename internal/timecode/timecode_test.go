// Copyright (C) 2026 D-Modem Authors
// SPDX-License-Identifier: AGPL-3.0-only

package timecode

import (
	"strings"
	"testing"
)

// TestCalendarRoundTrip checks that DaysFromCivil and CivilFromDays agree
// for each day from 1858 to 2200.
func TestCalendarRoundTrip(t *testing.T) {
	for d := DaysFromCivil(1858, 11, 17); d < DaysFromCivil(2200, 1, 1); d++ {
		y, m, dd := CivilFromDays(d)
		if got := DaysFromCivil(y, m, dd); got != d {
			t.Fatalf("day %d: %04d-%02d-%02d gives %d", d, y, m, dd, got)
		}
	}
	if got := DaysFromCivil(1858, 11, 17) + MJDOfUnixEpoch; got != 0 {
		t.Fatalf("MJD of 1858-11-17 = %d, want 0", got)
	}
	if got := Weekday(DaysFromCivil(2026, 12, 4)); got != 5 {
		t.Fatalf("2026-12-04 is weekday %d, want 5 (Friday)", got)
	}
}

// TestFormatNISTExample checks the format against the example line in the
// NIST description (nistime.fmt).
func TestFormatNISTExample(t *testing.T) {
	unix := DaysFromCivil(1988, 3, 2)*86400 + 21*3600 + 39*60 + 15
	c := New(unix, Full)
	c.DST = 83
	c.DUT1 = 0.3
	want := "47222 88-03-02 21:39:15 83 0 +.3 045.0 UTC(NIST) *"
	if got := c.String(); got != want {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
	c.AdvanceMs = 37.6
	c.OTM = OTMMeasured
	if got := c.String(); !strings.HasSuffix(got, " 037.6 UTC(NIST) #") {
		t.Fatalf("measured line %q", got)
	}
}

// TestFormatSlow checks the 300 bit/s format.
func TestFormatSlow(t *testing.T) {
	unix := DaysFromCivil(2026, 12, 4)*86400 + 3*3600 + 55*60 + 2
	c := New(unix, Slow)
	want := "26-12-04 03:55:02 00 0 045.0 UTC(NIST) *"
	if got := c.String(); got != want {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
}

// TestParseRoundTrip checks that Parse gives the fields that the format
// wrote, in the two formats.
func TestParseRoundTrip(t *testing.T) {
	for _, f := range []Format{Full, Slow} {
		unix := DaysFromCivil(2031, 6, 30)*86400 + 23*3600 + 59*60 + 58
		c := New(unix, f)
		c.DST, c.Leap, c.DUT1, c.AdvanceMs, c.OTM = 1, 1, -0.2, 12.3, OTMMeasured
		got, err := Parse("\r\n" + c.String())
		if err != nil {
			t.Fatalf("%v: %v", f, err)
		}
		if got.Unix() != unix || got.Format != f || got.DST != 1 || got.Leap != 1 ||
			got.AdvanceMs != 12.3 || got.OTM != OTMMeasured || got.Label != DefaultLabel {
			t.Fatalf("%v: got %+v", f, got)
		}
		if f == Full && got.DUT1 != -0.2 {
			t.Fatalf("DUT1 %v", got.DUT1)
		}
	}
}

// TestParseRejects checks that Parse refuses damaged lines.
func TestParseRejects(t *testing.T) {
	bad := []string{
		"",
		"National Institute of Standards and Technology",
		"47222 88-03-02 21:39:15 83 0 +.3 045.0 UTC(NIST)",   // no OTM
		"47223 88-03-02 21:39:15 83 0 +.3 045.0 UTC(NIST) *", // MJD does not agree
		"47222 88-13-02 21:39:15 83 0 +.3 045.0 UTC(NIST) *", // month 13
		"47222 88-03-02 25:39:15 83 0 +.3 045.0 UTC(NIST) *", // hour 25
		"47222 88-03-02 21:39:15 83 +.3 045.0 UTC(NIST) *",   // no leap flag
	}
	for _, s := range bad {
		if _, err := Parse(s); err == nil {
			t.Errorf("Parse(%q) gave no error", s)
		}
	}
}

// TestDSTCodes checks the daylight saving time code around the changes of
// 2026 (2026-03-08 and 2026-11-01).
func TestDSTCodes(t *testing.T) {
	cases := []struct {
		y, m, d int
		want    int
	}{
		{2026, 1, 1, 0},
		{2026, 1, 19, 99}, // 48 days before 2026-03-08
		{2026, 3, 7, 52},
		{2026, 3, 8, 51},
		{2026, 3, 9, 50},
		{2026, 7, 4, 50},
		{2026, 9, 14, 49}, // 48 days before 2026-11-01
		{2026, 10, 31, 2},
		{2026, 11, 1, 1},
		{2026, 11, 2, 0},
		{2026, 12, 31, 0},
	}
	for _, c := range cases {
		if got := DSTCode(DaysFromCivil(c.y, c.m, c.d), DSTUS); got != c.want {
			t.Errorf("%04d-%02d-%02d: %02d, want %02d", c.y, c.m, c.d, got, c.want)
		}
	}
	if got := DSTCode(DaysFromCivil(2026, 7, 4), DSTNone); got != 0 {
		t.Errorf("rule none gave %d", got)
	}
}

// TestLeapFlag checks the leap second flag from a small leap-seconds.list.
func TestLeapFlag(t *testing.T) {
	const list = `# a comment
#@	3960057600
3692217600	37	# 1 Jan 2017
3881520000	38	# 1 Jan 2023 (not real, for the test)
3913056000	37	# 1 Jan 2024 (not real, for the test)
`
	tab, err := ReadLeapTable(strings.NewReader(list))
	if err != nil {
		t.Fatal(err)
	}
	if tab.Expires != 3960057600-NTPToUnix {
		t.Fatalf("expires %d", tab.Expires)
	}
	cases := []struct {
		y, m, d int
		want    int
	}{
		{2016, 12, 1, 0}, // the first entry has no entry before it
		{2022, 12, 31, 1},
		{2022, 11, 30, 0},
		{2023, 12, 15, 2},
		{2026, 6, 30, 0},
	}
	for _, c := range cases {
		if got := tab.Flag(DaysFromCivil(c.y, c.m, c.d)); got != c.want {
			t.Errorf("%04d-%02d-%02d: %d, want %d", c.y, c.m, c.d, got, c.want)
		}
	}
	var none *LeapTable
	if none.Flag(0) != 0 {
		t.Error("nil table")
	}
}
