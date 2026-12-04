// Copyright (C) 2026 D-Modem Authors
// SPDX-License-Identifier: AGPL-3.0-only

package client

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/D-Modem/acts-go/internal/timecode"
)

// TestBest checks that the median uses the '#' samples when there are some.
func TestBest(t *testing.T) {
	s := func(otm byte, ms int) Sample {
		return Sample{Code: timecode.Code{OTM: otm}, Offset: time.Duration(ms) * time.Millisecond}
	}
	off, m, n := best([]Sample{s('*', 45), s('#', 3), s('#', 1), s('#', 2), s('#', 100)})
	if m != '#' || n != 4 || off != 2500*time.Microsecond {
		t.Fatalf("got %v %c %d", off, m, n)
	}
	off, m, n = best([]Sample{s('*', 40), s('*', 50), s('*', 45)})
	if m != '*' || n != 3 || off != 45*time.Millisecond {
		t.Fatalf("got %v %c %d", off, m, n)
	}
}

// TestRecordDrift writes two records and checks the drift between them.
func TestRecordDrift(t *testing.T) {
	path := filepath.Join(t.TempDir(), "acts.record")
	t0 := time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)
	if err := AppendRecord(path, Record{Time: t0, Offset: 0, Marker: '#', Used: 6, Set: "step"}); err != nil {
		t.Fatal(err)
	}
	prev, ok := LastRecord(path)
	if !ok || !prev.Time.Equal(t0) || prev.Set != "step" {
		t.Fatalf("got %+v %v", prev, ok)
	}
	// 86.4 ms in one day is 1 ppm.
	now := Record{Time: t0.Add(24 * time.Hour), Offset: 86400 * time.Microsecond, Marker: '#', Used: 6, Set: "no"}
	ppm, ok := Drift(prev, now)
	if !ok || ppm < 0.999 || ppm > 1.001 {
		t.Fatalf("drift %v %v", ppm, ok)
	}
}
