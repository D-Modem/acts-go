// Copyright (C) 2026 D-Modem Authors
// SPDX-License-Identifier: AGPL-3.0-only

package config

import (
	"strings"
	"testing"
	"time"
)

// TestParse reads sections, names in different forms, quotes and the
// typed values.
func TestParse(t *testing.T) {
	const text = `; comment
[Server]
Max-Sessions = 4
header = no
[timecode]
title = "A|B"
max_call = 12.5
advance = 30
`
	f, err := Parse(strings.NewReader(text), "test.conf")
	if err != nil {
		t.Fatal(err)
	}
	if n, err := f.Int("server", "max_sessions", 0); err != nil || n != 4 {
		t.Fatalf("max_sessions %d %v", n, err)
	}
	if b, err := f.Bool("SERVER", "header", true); err != nil || b {
		t.Fatalf("header %v %v", b, err)
	}
	if s := f.String("timecode", "title", ""); s != "A|B" {
		t.Fatalf("title %q", s)
	}
	if d, err := f.Seconds("timecode", "max-call", 0); err != nil || d != 12500*time.Millisecond {
		t.Fatalf("max_call %v %v", d, err)
	}
	if d, err := f.Milliseconds("timecode", "advance", 0); err != nil || d != 30*time.Millisecond {
		t.Fatalf("advance %v %v", d, err)
	}
	if err := f.Unknown("server", "max_sessions"); err == nil || !strings.Contains(err.Error(), "test.conf:4") {
		t.Fatalf("Unknown gave %v", err)
	}
}

// TestParseErrors checks the errors for lines that are not valid.
func TestParseErrors(t *testing.T) {
	for _, text := range []string{"[server\n", "no equals sign\n"} {
		if _, err := Parse(strings.NewReader(text), "x"); err == nil {
			t.Errorf("%q: no error", text)
		}
	}
	f, _ := Parse(strings.NewReader("[a]\nb = maybe\n"), "x")
	if _, err := f.Bool("a", "b", false); err == nil {
		t.Error("maybe is not a bool")
	}
}
