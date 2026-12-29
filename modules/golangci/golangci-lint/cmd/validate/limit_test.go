// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"dagger.io/dagger/core"
)

// The time given to timeout is never below the limit, and never 0, which would be none.
func TestLimitSeconds(t *testing.T) {
	for timeout, want := range map[time.Duration]string{
		time.Nanosecond: "1", time.Second: "1", time.Second + 1: "2", 15 * time.Minute: "900",
	} {
		if got := (limit{timeout: timeout}).seconds(); got != want {
			t.Errorf("%v is %s seconds, want %s", timeout, got, want)
		}
	}
}

// The limit ended a run that a SIGTERM ended, and only when there is a limit: the same
// status is otherwise another failure.
func TestLimitEnded(t *testing.T) {
	limited := limit{timeout: time.Second}
	exited := func(code int) error {
		return fmt.Errorf("wrapped: %w", &core.ExecError{ExitCode: code})
	}

	for _, c := range []struct {
		limit limit
		err   error
		want  bool
	}{
		{limited, exited(stopped), true},
		{limited, exited(137), false},
		{limited, errors.New("no session"), false},
		{limited, nil, false},
		{limit{}, exited(stopped), false},
	} {
		if got := c.limit.ended(c.err); got != c.want {
			t.Errorf("%v ended by %v: %t, want %t", c.limit.timeout, c.err, got, c.want)
		}
	}
}

// A run whose status says that it took too long failed for that, and only when there is
// a limit. What any other printed says why it failed.
func TestLimitReason(t *testing.T) {
	const printed = "boom"

	limited := limit{config: plantedConfig, timeout: time.Second}

	for code, want := range map[int]string{
		timedOut: limited.String(), coreutilsStopped: limited.String(), 3: printed, noGoFiles: printed,
	} {
		if got := limited.reason(code, printed); got != want {
			t.Errorf("reason(%d) = %q, want %q", code, got, want)
		}

		if got := (limit{}).reason(code, printed); got != printed {
			t.Errorf("reason(%d) with no limit = %q, want %q", code, got, printed)
		}
	}

	if got := limited.String(); got != "it took longer than 1s, the run.timeout of .golangci.yml" {
		t.Errorf("a limit of a second says %q", got)
	}
}
