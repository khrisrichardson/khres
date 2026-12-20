// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"testing"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/outcome"
)

// TestGather checks that a run whose every test passes judges clean, not as
// a run whose results it did not determine, and that a failing test is a
// finding.
func TestGather(t *testing.T) {
	t.Parallel()

	passing := report{Packages: []string{examplePackage}}

	run := outcome.NewRun("go test", "1.27.5")
	gather(run, []report{passing, passing})
	run.Invocations[0].WithExitCode(0).WithExecutionSuccessful(true)

	if err := outcome.Err(run); err != nil {
		t.Errorf("an all-pass run judges %v, want clean", err)
	}

	failing := report{
		Packages: []string{examplePackage},
		Results:  results([]key{{pkg: examplePackage, test: "TestA"}}, nil, nil, nil),
	}

	run = outcome.NewRun("go test", "1.27.5")
	gather(run, []report{passing, failing})
	run.Invocations[0].WithExitCode(failingExitCode).WithExecutionSuccessful(true)

	if err := outcome.Err(run); err == nil {
		t.Error("a run with a failing test judges clean, want findings")
	}
}
