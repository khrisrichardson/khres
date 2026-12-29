// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"dagger.io/dagger/core"
)

const (
	// timedOut is the status golangci-lint exits with, as its pkg/exitcodes names it,
	// when its linters ended after its run.timeout.
	timedOut = 4
	// stopped is the status of a run that timeout, which limit.on starts it by, ended
	// at that time: that of a process a SIGTERM ended.
	stopped = 143
	// coreutilsStopped is the status of such a run where timeout is that of GNU
	// coreutils, which has one of its own, and not that of BusyBox.
	coreutilsStopped = 124
)

// limit is how long a run of golangci-lint may take.
type limit struct {
	// config is the configuration that says so, by its path in the workspace.
	config string
	// timeout is its run.timeout, 0 for no limit.
	timeout time.Duration
}

// String says that a run took longer than the limit, and where the limit is set.
func (l limit) String() string {
	return fmt.Sprintf("it took longer than %s, the run.timeout of %s", l.timeout, l.config)
}

// on returns ctr, whose entrypoint is golangci-lint, with one that ends it at the
// limit. golangci-lint itself reads its run.timeout only once its linters have ended,
// so a linter that takes hours would run until something else stopped the check,
// which would name neither the module nor the reason.
func (l limit) on(ctx context.Context, ctr *core.Container) (*core.Container, error) {
	if l.timeout == 0 {
		return ctr, nil
	}

	entrypoint, err := ctr.Entrypoint(ctx)
	if err != nil {
		return nil, fmt.Errorf("read how golangci-lint is started: %w", err)
	}

	return ctr.WithEntrypoint(slices.Concat([]string{"timeout", l.seconds()}, entrypoint)), nil
}

// seconds returns the limit in whole seconds, rounded up, as timeout takes it: 0
// would be no limit.
func (l limit) seconds() string {
	return strconv.FormatInt(int64((l.timeout+time.Second-1)/time.Second), 10)
}

// ended reports whether err, that of running golangci-lint, says the limit ended it.
// The status is an error whatever a run expects: Dagger returns none from 128 to 191,
// which are those of a process a signal ended.
func (l limit) ended(err error) bool {
	var failed *core.ExecError

	return l.timeout > 0 && errors.As(err, &failed) && failed.ExitCode == stopped
}

// reason returns why a run that exited with code, and printed stderr, failed: that it
// took longer than the limit, when its status says so, and stderr otherwise.
func (l limit) reason(code int, stderr string) string {
	if l.timeout > 0 && (code == timedOut || code == coreutilsStopped) {
		return l.String()
	}

	return stderr
}
