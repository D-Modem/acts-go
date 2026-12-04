// Copyright (C) 2026 D-Modem Authors
// SPDX-License-Identifier: AGPL-3.0-only

// Package timecode makes and parses the lines of the ACTS time code.
package timecode

// MJDOfUnixEpoch is the Modified Julian Date of 1970-01-01.
const MJDOfUnixEpoch = 40587

// DaysFromCivil gives the number of days from 1970-01-01 to a date in the
// proleptic Gregorian calendar (the algorithm of Howard Hinnant).
func DaysFromCivil(year, month, day int) int64 {
	y := int64(year)
	if month <= 2 {
		y--
	}
	era := y
	if era < 0 {
		era -= 399
	}
	era /= 400
	yoe := y - era*400
	mp := (int64(month) + 9) % 12
	doy := (153*mp+2)/5 + int64(day) - 1
	doe := yoe*365 + yoe/4 - yoe/100 + doy
	return era*146097 + doe - 719468
}

// CivilFromDays gives the year, month and day of a day number that counts
// from 1970-01-01 (the algorithm of Howard Hinnant).
func CivilFromDays(days int64) (year, month, day int) {
	z := days + 719468
	era := z
	if era < 0 {
		era -= 146096
	}
	era /= 146097
	doe := z - era*146097
	yoe := (doe - doe/1460 + doe/36524 - doe/146096) / 365
	doy := doe - (365*yoe + yoe/4 - yoe/100)
	mp := (5*doy + 2) / 153
	d := doy - (153*mp+2)/5 + 1
	m := mp + 3
	if mp >= 10 {
		m = mp - 9
	}
	y := yoe + era*400
	if m <= 2 {
		y++
	}
	return int(y), int(m), int(d)
}

// Weekday gives the day of the week of a day number (0 is Sunday).
func Weekday(days int64) int {
	return int(((days+4)%7 + 7) % 7)
}

// DaysInMonth gives the number of days in a month of a year.
func DaysInMonth(year, month int) int {
	switch month {
	case 2:
		if (year%4 == 0 && year%100 != 0) || year%400 == 0 {
			return 29
		}
		return 28
	case 4, 6, 9, 11:
		return 30
	}
	return 31
}

// NthSunday gives the day number of the n-th Sunday (n counts from 1) of a
// month.
func NthSunday(year, month, n int) int64 {
	first := DaysFromCivil(year, month, 1)
	firstSunday := first + int64((7-Weekday(first))%7)
	return firstSunday + 7*int64(n-1)
}
