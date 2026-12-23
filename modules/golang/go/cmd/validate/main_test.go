// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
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
		Results:  results([]key{{pkg: examplePackage, test: exampleTest}}, nil, nil, nil),
	}

	run = outcome.NewRun("go test", "1.27.5")
	gather(run, []report{passing, failing})
	run.Invocations[0].WithExitCode(failingExitCode).WithExecutionSuccessful(true)

	if err := outcome.Err(run); err == nil {
		t.Error("a run with a failing test judges clean, want findings")
	}
}

// TestGatherListsWhatGoTestReported checks that a run lists the packages go
// test's events name, each as reported, and no other.
func TestGatherListsWhatGoTestReported(t *testing.T) {
	t.Parallel()

	r, err := read(`{"Action":"pass","Package":"` + examplePackage + `"}`)
	if err != nil {
		t.Fatal(err)
	}

	run := outcome.NewRun("go test", "1.27.5")
	gather(run, []report{r})

	if len(run.Artifacts) != 1 || *run.Artifacts[0].Location.URI != examplePackage {
		t.Fatalf("artifacts = %v, want only %s", run.Artifacts, examplePackage)
	}

	got := run.Artifacts[0].Properties.Properties
	if got[outcome.Examined] != outcome.ExaminedReported ||
		got["kind"] != string(outcome.KindGoPackage) {
		t.Errorf("properties = %v, want a reported Go package", got)
	}
}

func TestReason(t *testing.T) {
	t.Parallel()

	events := make([]string, 0, reasonLines+5)
	for i := range reasonLines + 5 {
		events = append(events, fmt.Sprintf(`{"Action":"output","Output":"%d"}`, i))
	}

	stdout := strings.Join(events, "\n") + "\n"

	for _, c := range []struct {
		name, stderr, stdout string
		serr                 error
		want                 string
	}{
		{"stderr", "go: no Go files\n", stdout, nil, "go: no Go files"},
		{"unreadable", "", stdout, errors.New("lost"), "its stderr could not be read: lost"},
		{"silent", " \n", "", nil, "it printed nothing on stderr or stdout"},
		{
			"stdout", "", stdout, nil,
			"it printed nothing on stderr; its last events on stdout:\n" +
				strings.Join(events[5:], "\n"),
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			if got := reason(c.stderr, c.serr, c.stdout); got != c.want {
				t.Errorf("reason() = %q, want %q", got, c.want)
			}
		})
	}
}
