// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
)

// Under --strict commitlint's status alone tells what it found from a failure of
// its own, and a run that found something carries what it printed.
func TestJudge(t *testing.T) {
	for _, c := range []struct {
		code int
		want outcome.Outcome
	}{
		{0, outcome.Clean},
		{1, outcome.CouldNotRun},
		{warningsExitCode, outcome.Findings},
		{errorsExitCode, outcome.Findings},
		{9, outcome.CouldNotRun},
	} {
		run := outcome.NewRun("commitlint", "21.0.0")
		outcome.Given(run, outcome.KindGitCommits, "git:0123456789abcdef")

		if err := judge(run, c.code, "header too long", ""); err != nil {
			outcome.Failed(run, err)
		}

		if got := outcome.Of(run); got != c.want {
			t.Errorf("status %d ends %v, want %v", c.code, got, c.want)
		}
	}
}

// TestWithoutMergeSuffix checks that only a squash merge's " (#N)" at the end
// of the header goes, and the body and any other parentheses stay.
func TestWithoutMergeSuffix(t *testing.T) {
	const body = "\n\nThe body (#7).\n\nSigned-off-by: A <a@example.com>\n"
	for _, c := range []struct{ in, want string }{
		{"feat(ci): analyze the code (#31)" + body, "feat(ci): analyze the code" + body},
		{"feat(ci): analyze the code" + body, "feat(ci): analyze the code" + body},
		{"feat(ci): analyze the code (#31)", "feat(ci): analyze the code"},
		{"fix: keep (#31) inside" + body, "fix: keep (#31) inside" + body},
		{"fix: keep (#x)" + body, "fix: keep (#x)" + body},
	} {
		if got := withoutMergeSuffix(c.in); got != c.want {
			t.Errorf("withoutMergeSuffix(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
