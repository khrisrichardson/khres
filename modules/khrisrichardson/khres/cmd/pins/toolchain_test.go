// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
)

// A receipt says that the checksum database is off when the policy says so, and nothing of
// it otherwise. A policy that cannot be read is an error.
func TestNoteUnverified(t *testing.T) {
	for contents, want := range map[string]bool{
		"": false, "env: {GOSUMDB: off}": true, "env: {GOSUMDB: sum.golang.org}": false,
	} {
		run := outcome.NewRun("planted", "")
		if err := noteUnverified(t.Context(), run, tree.Files{policy.File: contents}); err != nil {
			t.Fatal(err)
		}

		if got := strings.Contains(notes(run), "GOSUMDB is off"); got != want {
			t.Errorf("with the policy %q the receipt says %q; want the note: %t", contents,
				notes(run), want)
		}
	}

	if err := noteUnverified(t.Context(), outcome.NewRun("planted", ""),
		tree.Files{policy.File: "env: {GOSUMDB: planted}"}); err == nil {
		t.Error("a policy that cannot be read is no error")
	}
}

// notes returns what the notes of run say, a line each.
func notes(run *sarif.Run) string {
	var said []string

	for _, invocation := range run.Invocations {
		for _, n := range invocation.ToolExecutionNotifications {
			said = append(said, *n.Message.Text)
		}
	}

	return strings.Join(said, "\n")
}
