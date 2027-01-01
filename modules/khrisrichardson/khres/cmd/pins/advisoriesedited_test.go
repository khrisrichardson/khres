// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/advisories"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"

	"dagger/pins/floors"
)

// An edit of the advisories is found, what changed since they were written is a note, and
// what cannot be compared could not run.
func TestAdvisoriesEdited(t *testing.T) {
	long := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)

	written, err := advisories.Write(
		t.Context(), plantedSource{long}.client(), tree.Files(plantedWidgets))
	if err != nil {
		t.Fatal(err)
	}

	for name, c := range map[string]struct {
		// files are the workspace's, plantedWidgets when nil.
		files       map[string]string
		change      edit
		modified    time.Time
		want        outcome.Outcome
		says, notes string
	}{
		"as written": {modified: long, want: outcome.Clean},
		"another vulnerability": {
			change: editID, modified: long, want: outcome.Findings,
			says: "go GO-0000-0001 is missing",
		},
		"a lower fix": {
			change: editFix, modified: long, want: outcome.Findings,
			says: "says >=0,<0.9.0 of example.com/widget, and osv.dev says >=0,<1.2.0",
		},
		"no release for the fix": {
			change: editNoFix, modified: long, want: outcome.Findings,
			says: "from what 1.2.0 fixes to no release, and it would now be to 1.2.0",
		},
		"of another package": {
			change: edit{`"example.com/widget"`, `"example.com/gadget"`}, modified: long,
			want: outcome.Findings, says: "says nothing of example.com/widget",
		},
		"changed since": {
			change: editFix, modified: time.Now(), want: outcome.Clean,
			notes: "since advisories.json was written, " + time.Now().UTC().Format(time.DateOnly),
		},
		"no section": {
			change: edit{`"go": {`, `"other": {`}, modified: long, want: outcome.Findings,
			says: "go every package has no section in the file",
		},
		"no day": {
			change: edit{`"askedOn"`, `"on"`}, modified: long, want: outcome.CouldNotRun,
			says: "does not say when it was written",
		},
		"nothing pinned": {
			files: plantedEmpty, modified: long, want: outcome.CouldNotRun, says: "nothing was judged",
		},
		"no file": {
			files: map[string]string{}, modified: long, want: outcome.CouldNotRun,
			says: "there is no advisories.json",
		},
	} {
		t.Run(name, func(t *testing.T) {
			source := tree.Files(maps.Clone(c.files))
			if c.files == nil {
				source = maps.Clone(plantedWidgets)
			}

			if c.files == nil || len(c.files) > 0 {
				source[floors.File] = strings.NewReplacer(c.change...).Replace(string(written))
			}

			run := outcome.NewRun("pins advisories-edited", "v0.0.0")
			if err := judgeEdited(
				t.Context(), run, plantedSource{c.modified}.client(), source); err != nil {
				outcome.Failed(run, err)
			}

			said := ""
			if err := outcome.Err(run); err != nil {
				said = err.Error()
			}

			if got := outcome.Of(run); got != c.want || !strings.Contains(said, c.says) ||
				!strings.Contains(notes(run), c.notes) {
				t.Errorf("it ended %s, %q, with the notes %q; want %s, %q, %q",
					got, said, notes(run), c.want, c.says, c.notes)
			}
		})
	}
}

// A registry that the policy has read in place of a public one is named in a note, since what
// it says is not what the public one does.
func TestAdvisoriesEdited_Registries(t *testing.T) {
	long := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)
	client := plantedSource{long}.client()
	source := tree.Files(maps.Clone(plantedWidgets))

	written, err := advisories.Write(t.Context(), client, source)
	if err != nil {
		t.Fatal(err)
	}

	source[floors.File] = string(written)
	source[policy.File] = "packageRules:\n- description: a mirror\n  matchDatasources: [npm]\n" +
		"  registryUrls: ['https://npm.example.com/mirror/']\n"

	run := outcome.NewRun("pins advisories-edited", "v0.0.0")
	if err := judgeEdited(t.Context(), run, client, source); err != nil {
		t.Fatal(err)
	}

	const want = "npm from https://npm.example.com/mirror"
	if got := notes(run); !strings.Contains(got, want) {
		t.Errorf("the notes are %q, want one with %q", got, want)
	}
}
