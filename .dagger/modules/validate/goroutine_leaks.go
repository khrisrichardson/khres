// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"

	"dagger/validate/internal/dagger"
	"dagger/validate/leaks"
)

// goroutineLeaksFiles is what GoroutineLeaks reads: the Go files.
var goroutineLeaksFiles = declaration.Files{Inputs: leaks.Inputs}

// GoroutineLeaks fails when a package's tests would pass with a goroutine left running.
//
// A goroutine that outlives what started it holds its memory until the program
// ends, and no result shows it. goleak's VerifyTestMain fails a package's tests
// when one is still running after them, so each package that starts goroutines
// and has tests calls it from its TestMain. What starts one is a go statement,
// or a method Go, as errgroup's Group has. Its receipt examines each such
// package, and finds each that lacks the call, at its directory.
// +check
func (*Validate) GoroutineLeaks(ctx context.Context, ws *dagger.Workspace) error {
	return verdict(ctx, leaks.Check, goroutineLeaksFiles.Source(ws))
}
