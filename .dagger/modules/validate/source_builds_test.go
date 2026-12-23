// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
)

// TestJudgeBuild checks that a build fails for each vulnerability a tagged
// release fixes, saying what fixes it, a floor or the workspace's Go, and that
// one nothing fixes is named in a note without failing it.
func TestJudgeBuild(t *testing.T) {
	const (
		file     = "modules/example/widget/cmd/widget/tool.yaml"
		firstID  = "GO-2026-1"
		secondID = "GO-2026-2"
		thirdID  = "GO-2026-3"
	)

	floor := fix{firstID, "example.com/parser", "v1.2.3"}
	standard := fix{secondID, stdlib, "v1.27.6"}

	for name, c := range map[string]struct {
		fixes       []fix
		unfixed     []string
		wants, note []string
	}{
		"clean": {},
		"floor": {
			fixes: []fix{floor},
			wants: []string{firstID, "example.com/parser v1.2.3", "floor that builds with it"},
		},
		"standard library": {
			fixes: []fix{standard},
			wants: []string{secondID, "Go 1.27.6", "workspace's Go pin", "no floor can fix"},
		},
		"unfixed": {unfixed: []string{thirdID, "GO-2026-4"}, note: []string{thirdID + ", GO-2026-4"}},
		"both at once": {
			fixes: []fix{floor, standard}, unfixed: []string{thirdID},
			wants: []string{firstID, secondID}, note: []string{thirdID},
		},
	} {
		t.Run(name, func(t *testing.T) {
			run := outcome.NewRun("validate source-builds", "test")
			judgeBuild(run, file, c.fixes, c.unfixed)

			if how := run.Artifacts[0].Properties.Properties[outcome.Examined]; how !=
				outcome.ExaminedGiven {
				t.Errorf("the record is %v, want given: what builds it does not say it read it", how)
			}

			err := outcome.Err(run)
			if (err != nil) != (len(c.fixes) > 0) || len(run.Results) != len(c.fixes) {
				t.Fatalf("%d fixes gave %d results and %v", len(c.fixes), len(run.Results), err)
			}

			var said strings.Builder
			for _, r := range run.Results {
				said.WriteString(*r.Message.Text + "\n")
			}

			holds(t, "results", said.String(), c.wants)

			var notes strings.Builder
			for _, n := range run.Invocations[0].ToolExecutionNotifications {
				notes.WriteString(*n.Message.Text + "\n")
			}

			if len(c.unfixed) == 0 && notes.Len() > 0 {
				t.Errorf("no unfixed vulnerability, yet a note says %q", notes.String())
			}

			holds(t, "notes", notes.String(), c.note)
		})
	}
}

// holds fails t unless text, what a receipt says in part, holds each of wants.
func holds(t *testing.T, part, text string, wants []string) {
	t.Helper()

	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("%s = %q, want %q", part, text, want)
		}
	}
}
