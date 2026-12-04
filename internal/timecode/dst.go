// Copyright (C) 2026 D-Modem Authors
// SPDX-License-Identifier: AGPL-3.0-only

package timecode

import (
	"fmt"
	"strings"
)

// DSTRule is the rule that sets the two-digit daylight saving time code.
type DSTRule int

const (
	// DSTNone always sends 00 (standard time).
	DSTNone DSTRule = iota
	// DSTUS is the rule of the United States since 2007: daylight saving
	// time from the second Sunday of March to the first Sunday of November.
	DSTUS
)

// ParseDSTRule gives the rule for a configuration value ("us" or "none").
func ParseDSTRule(s string) (DSTRule, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "us", "":
		return DSTUS, nil
	case "none", "no", "off":
		return DSTNone, nil
	}
	return DSTNone, fmt.Errorf("dst: %q is not us or none", s)
}

// DSTCode gives the ACTS daylight saving time code (00 to 99) for a UTC day
// number. 00 is standard time and 50 is daylight saving time. 99 to 51
// counts down to the change to daylight saving time (51 on the day of the
// change). 49 to 01 counts down to the change to standard time (01 on the
// day of the change). The count changes at 00:00 UTC.
func DSTCode(utcDays int64, rule DSTRule) int {
	if rule == DSTNone {
		return 0
	}
	year, _, _ := CivilFromDays(utcDays)
	start := NthSunday(year, 3, 2)
	end := NthSunday(year, 11, 1)
	switch {
	case utcDays <= start:
		if n := start - utcDays; n <= 48 {
			return int(51 + n)
		}
		return 0
	case utcDays <= end:
		if n := end - utcDays; n <= 48 {
			return int(1 + n)
		}
		return 50
	}
	if n := NthSunday(year+1, 3, 2) - utcDays; n <= 48 {
		return int(51 + n)
	}
	return 0
}
