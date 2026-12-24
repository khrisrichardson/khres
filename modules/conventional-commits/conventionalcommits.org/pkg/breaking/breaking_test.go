// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package breaking

import (
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
)

const (
	// check is the name the tests' receipts give the check.
	check = "test breaking"
	// previous is the newest release the tests compare against.
	previous = "v0.2.0"
)

// change is a break, by what it says.
type change string

func (c change) String() string { return string(c) }

// TestJudge checks that a break fails unless HEAD's message is marked breaking
// or its parent shows it already, and that one that fails is named, alone, with
// the release it is since.
func TestJudge(t *testing.T) {
	const (
		unmarked = "feat(tool): drop path\n\nSigned-off-by: A <a@example.com>"
		marked   = "feat(tool)!: drop path\n\nSigned-off-by: A <a@example.com>"
		footer   = "feat(tool): drop path\n\nBREAKING CHANGE: path is gone"
	)

	const old, added change = "pkg.Old: removed", "pkg.New: removed"

	for _, c := range []struct {
		name        string
		message     string
		before, now []change
		want        outcome.Outcome
	}{
		{"none", unmarked, nil, nil, outcome.Clean},
		{"HEAD's, unmarked", unmarked, []change{old}, []change{old, added}, outcome.Findings},
		{"HEAD's, marked with !", marked, []change{old}, []change{old, added}, outcome.Clean},
		{"HEAD's, marked with a footer", footer, nil, []change{added}, outcome.Clean},
		{"its parent's, unmarked", unmarked, []change{old}, []change{old}, outcome.Clean},
		{"one HEAD mends", unmarked, []change{old}, nil, outcome.Clean},
	} {
		run := outcome.NewRun(check, "test")
		outcome.Reported(run, outcome.KindDirectory, "tool")
		Judge(run, &History{Previous: previous, Message: c.message}, c.before, c.now)

		if got := outcome.Of(run); got != c.want {
			t.Errorf("%s: Judge() gives %v, want %v", c.name, got, c.want)
		}

		if err := outcome.Err(run); c.want == outcome.Findings &&
			(err == nil || !strings.Contains(err.Error(), previous) ||
				!strings.Contains(err.Error(), added.String()) ||
				strings.Contains(err.Error(), old.String())) {
			t.Errorf("%s: outcome.Err() = %v, want %s alone named, with %s",
				c.name, err, added, previous)
		}
	}
}

// TestUnreleased checks how a repository with no release is judged: with no
// tag at all it passes, noting that nothing was compared, but not in a shallow
// clone, which may have left them out; with tags matching none of the release
// pattern it cannot run, naming the pattern.
func TestUnreleased(t *testing.T) {
	for _, c := range []struct {
		name    string
		tags    []string
		shallow bool
		want    outcome.Outcome
		reason  string
	}{
		{"no tag at all", nil, false, outcome.Clean, ""},
		{"no tag in a shallow clone", nil, true, outcome.CouldNotRun, "--unshallow"},
		{
			"per-module tags",
			[]string{"tools/foo/v1.0.0"},
			false,
			outcome.CouldNotRun, ReleasePattern,
		},
		{
			"tags without the v",
			[]string{"1.0.0", "1.1.0"},
			true,
			outcome.CouldNotRun, ReleasePattern,
		},
	} {
		run := outcome.NewRun(check, "test")
		if err := unreleased(run, c.tags, c.shallow); err != nil {
			outcome.Failed(run, err)
		}

		if got := outcome.Of(run); got != c.want {
			t.Errorf("%s: unreleased() gives %v, want %v", c.name, got, c.want)
		}

		if err := outcome.Err(run); c.want == outcome.CouldNotRun &&
			(err == nil || !strings.Contains(err.Error(), c.reason)) {
			t.Errorf("%s: outcome.Err() = %v, want %s named", c.name, err, c.reason)
		}
	}
}
