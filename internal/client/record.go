// Copyright (C) 2026 D-Modem Authors
// SPDX-License-Identifier: AGPL-3.0-only

package client

import (
	"bufio"
	"fmt"
	"os"
	"strings"
	"time"
)

// Record is one line of the record file: the result of one call.
type Record struct {
	Time   time.Time     // The local time of the measurement (UTC).
	Offset time.Duration // The offset that the call found.
	Marker byte          // '#' or '*'.
	Used   int           // The number of samples in Offset.
	Set    string        // "no", "step" or "slew": the change to the clock.
}

// format gives the text of a record: one line, with fields between spaces.
func (r Record) format() string {
	return fmt.Sprintf("%s %+.6f %c %d %s\n", r.Time.UTC().Format(time.RFC3339Nano),
		r.Offset.Seconds(), r.Marker, r.Used, r.Set)
}

// parseRecord parses one line of the record file.
func parseRecord(line string) (Record, bool) {
	f := strings.Fields(line)
	if len(f) != 5 || len(f[2]) != 1 {
		return Record{}, false
	}
	t, err := time.Parse(time.RFC3339Nano, f[0])
	if err != nil {
		return Record{}, false
	}
	var secs float64
	var used int
	if _, err := fmt.Sscan(f[1], &secs); err != nil {
		return Record{}, false
	}
	if _, err := fmt.Sscan(f[3], &used); err != nil {
		return Record{}, false
	}
	return Record{Time: t, Offset: time.Duration(secs * float64(time.Second)), Marker: f[2][0], Used: used, Set: f[4]}, true
}

// LastRecord gives the last valid record of a record file.
func LastRecord(path string) (Record, bool) {
	f, err := os.Open(path)
	if err != nil {
		return Record{}, false
	}
	defer f.Close()
	var last Record
	found := false
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if r, ok := parseRecord(sc.Text()); ok {
			last, found = r, true
		}
	}
	return last, found
}

// AppendRecord adds a record to the end of a record file.
func AppendRecord(path string, r Record) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(r.format()); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// Drift gives the frequency error of the local clock in parts per million
// from the last record to this one. A positive value means that the local
// clock is slow. If the last call changed the clock, the clock started
// with no offset at that time. It gives false if the time between the two
// records is less than one minute.
func Drift(prev, now Record) (float64, bool) {
	elapsed := now.Time.Sub(prev.Time)
	if elapsed < time.Minute {
		return 0, false
	}
	start := prev.Offset
	if prev.Set != "no" {
		start = 0
	}
	return float64(now.Offset-start) / float64(elapsed) * 1e6, true
}
