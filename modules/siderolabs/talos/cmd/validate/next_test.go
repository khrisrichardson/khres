// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
)

// The next release judges what is at it or at an earlier one, in Talos's order of versions, and
// nothing that is at a later one.
func TestNotLater(t *testing.T) {
	const next = "v1.16.0-alpha.0"

	for running, later := range map[string]bool{
		"v1.15.4": false, "1.15.4": false, next: false, "v1.16.0-alpha.1": true, "v1.16.0": true,
		"1.16.1": true, "": false,
	} {
		err := notLater(next, "cluster.yaml", running)
		if (err != nil) != later {
			t.Errorf("notLater(%q) = %v, want an error: %v", running, err, later)
		}

		if later && !strings.Contains(err.Error(), "cluster.yaml is for Talos "+running) {
			t.Errorf("notLater(%q) = %v, which names neither the file nor its release", running, err)
		}
	}
}

// A clean receipt names the release it judged by.
func TestNoteRelease(t *testing.T) {
	run := outcome.NewRun("talos-validate clusters next", "v0.0.0")
	outcome.Given(run, outcome.KindFile, "cluster.yaml")
	judge(run, nil)
	noteRelease(run, "v1.16.0")

	notes := run.Invocations[0].ToolExecutionNotifications
	if len(notes) != 1 || *notes[0].Message.Text != "judged by Talos v1.16.0 as the next release" {
		t.Errorf("notes = %v, want one naming the release", notes)
	}

	if got := outcome.Of(run); got != outcome.Clean {
		t.Errorf("outcome = %v, want %v", got, outcome.Clean)
	}
}
