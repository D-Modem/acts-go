// Copyright (C) 2026 D-Modem Authors
// SPDX-License-Identifier: AGPL-3.0-only

//go:build linux

package client

import (
	"reflect"
	"time"

	"golang.org/x/sys/unix"
)

// StepClock adds offset to the system clock at once. It must have the
// CAP_SYS_TIME capability (for example, root).
func StepClock(offset time.Duration) error {
	tv := unix.NsecToTimeval(time.Now().Add(offset).UnixNano())
	return unix.Settimeofday(&tv)
}

// SlewClock adds offset to the system clock slowly (as adjtime does), so
// that the clock does not jump. It must have the CAP_SYS_TIME capability.
func SlewClock(offset time.Duration) error {
	var tx unix.Timex
	tx.Modes = unix.ADJ_OFFSET_SINGLESHOT
	// The type of Offset is different on 32-bit and 64-bit systems.
	reflect.ValueOf(&tx.Offset).Elem().SetInt(offset.Microseconds())
	_, err := unix.Adjtimex(&tx)
	return err
}
