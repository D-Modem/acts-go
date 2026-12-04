// Copyright (C) 2026 D-Modem Authors
// SPDX-License-Identifier: AGPL-3.0-only

package timecode

import (
	"bufio"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
)

// NTPToUnix is the number of seconds from 1900-01-01 (the NTP epoch) to
// 1970-01-01 (the Unix epoch).
const NTPToUnix = 2208988800

// DefaultLeapFile is the usual location of leap-seconds.list.
const DefaultLeapFile = "/usr/share/zoneinfo/leap-seconds.list"

// LeapEntry is one entry of leap-seconds.list: from UnixTime, TAI - UTC is
// TAIMinusUTC seconds.
type LeapEntry struct {
	UnixTime    int64
	TAIMinusUTC int
}

// LeapTable is the table of leap seconds.
type LeapTable struct {
	Entries []LeapEntry
	// Expires is the Unix time after which the table is not valid (0 if
	// the file does not give it).
	Expires int64
}

// ReadLeapTable reads a table in the format of leap-seconds.list.
func ReadLeapTable(r io.Reader) (*LeapTable, error) {
	t := &LeapTable{}
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "#@") {
			if f := strings.Fields(line[2:]); len(f) > 0 {
				if v, err := strconv.ParseInt(f[0], 10, 64); err == nil {
					t.Expires = v - NTPToUnix
				}
			}
			continue
		}
		if line == "" || line[0] == '#' {
			continue
		}
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		ntp, err1 := strconv.ParseInt(f[0], 10, 64)
		off, err2 := strconv.Atoi(f[1])
		if err1 != nil || err2 != nil {
			continue
		}
		t.Entries = append(t.Entries, LeapEntry{UnixTime: ntp - NTPToUnix, TAIMinusUTC: off})
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	sort.Slice(t.Entries, func(i, j int) bool { return t.Entries[i].UnixTime < t.Entries[j].UnixTime })
	return t, nil
}

// LoadLeapFile reads a table from a file in the format of leap-seconds.list.
func LoadLeapFile(path string) (*LeapTable, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return ReadLeapTable(f)
}

// Flag gives the ACTS leap second flag for a UTC day number: 0 if there is
// no leap second at the end of the month, 1 if a second is added and 2 if
// a second is deleted. A nil table gives 0.
func (t *LeapTable) Flag(utcDays int64) int {
	if t == nil {
		return 0
	}
	year, month, _ := CivilFromDays(utcDays)
	month++
	if month > 12 {
		month = 1
		year++
	}
	next := DaysFromCivil(year, month, 1) * 86400
	for i := 1; i < len(t.Entries); i++ {
		if t.Entries[i].UnixTime == next {
			if t.Entries[i].TAIMinusUTC > t.Entries[i-1].TAIMinusUTC {
				return 1
			}
			return 2
		}
	}
	return 0
}
