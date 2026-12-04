// Copyright (C) 2026 D-Modem Authors
// SPDX-License-Identifier: AGPL-3.0-only

//go:build !linux

package client

import (
	"errors"
	"time"
)

// errClock is the error of StepClock and SlewClock on this system.
var errClock = errors.New("this system does not support a change to the clock from acts")

// StepClock is not supported on this system.
func StepClock(offset time.Duration) error { return errClock }

// SlewClock is not supported on this system.
func SlewClock(offset time.Duration) error { return errClock }
