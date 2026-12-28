// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package apply

import (
	"context"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// commitOf returns a commit whose object ID is c repeated.
func commitOf(c string) string { return strings.Repeat(c, 40) }

// gitRepository is a Git repository at its address: what its tags and its branches name,
// and the parent of each commit it serves.
type gitRepository struct {
	address        string
	tags, branches map[string]string
	parents        map[string]string
	// down is what can't be asked of it, by the name of the Lookups' field.
	down string
}

// lookups returns Lookups that ask r alone.
func (r *gitRepository) lookups() *Lookups {
	named := func(field string, refs map[string]string) func(
		context.Context, string, string,
	) (string, bool, error) {
		return func(_ context.Context, url, name string) (string, bool, error) {
			if r.down == field || url != r.address {
				return "", false, errDown
			}

			commit, ok := refs[name]

			return commit, ok, nil
		}
	}

	return &Lookups{
		Commit: named("Commit", r.tags), Branch: named("Branch", r.branches),
		Tags: func(_ context.Context, url string) (map[string]string, error) {
			if r.down == "Tags" || url != r.address {
				return nil, errDown
			}

			return r.tags, nil
		},
		Contains: func(_ context.Context, url, descendant, ancestor string) (bool, error) {
			if r.down == "Contains" || url != r.address {
				return false, errDown
			}

			for at := descendant; at != ""; at = r.parents[at] {
				if at == ancestor {
					return true, nil
				}
			}

			return false, nil
		},
	}
}

// An Action moves, by its commit, only to one that a tag of a newer version names. Its
// path in the repository, and what else uses the commit, stay.
func TestRunActions(t *testing.T) {
	const (
		file   = "ci.yaml"
		action = "pkg:github/o/actions"
	)

	// The pinned commit has a tag that moves with its line besides its full version, the
	// newest one with no version, and the bundle has versions of another name.
	var (
		older, pinned, newest = commitOf("1"), commitOf("2"), commitOf("3")
		untagged, unversioned = commitOf("4"), commitOf("5")
		bundled, fork         = commitOf("6"), commitOf("7")
		rebuilt               = commitOf("8")
	)

	source := gitRepository{
		address: "https://github.com/o/actions",
		tags: map[string]string{
			"v2.0.8": older, "v2.0": pinned, "v2.0.9": pinned, "v2.0.10": newest, "stable": newest,
			"v2.0.9+rebuilt": rebuilt, "nightly": unversioned, "bundle-v3.0.0": bundled,
		},
	}

	uses := func(commit string) string {
		return "a: o/actions/init@" + commit + " # pin: " + action + "\n" +
			"b: o/actions@" + commit + " # pin: " + action + "\nc: " + commit + "\n"
	}

	for name, tt := range map[string]struct {
		at, down   string
		offered    offer
		moves      bool
		rule, says string
	}{
		"moves": {at: pinned, offered: offer{newest, newest}, moves: true},
		"a fork's commit": {
			at: pinned, offered: offer{fork, fork}, rule: RuleMissing, says: "no tag of " + action,
		},
		"an older tag": {
			at: pinned, offered: offer{older, older}, rule: RuleDowngrade, says: "v2.0.8",
		},
		"another commit of its version": {
			at: pinned, offered: offer{rebuilt, rebuilt}, rule: RuleDowngrade, says: "+rebuilt",
		},
		"the pin has no version": {
			at: untagged, offered: offer{newest, newest}, rule: RuleOrder,
			says: "names commit " + untagged + ", which is pinned",
		},
		"the offer has no version": {
			at: pinned, offered: offer{unversioned, unversioned}, rule: RuleOrder, says: "nightly",
		},
		"another line of versions": {
			at: pinned, offered: offer{bundled, bundled}, rule: RuleOrder, says: "bundle-v3.0.0",
		},
		"a tag in place of a commit": {
			at: pinned, offered: offer{"v2.0.10", newest}, rule: RuleCommit, says: "commit alone",
		},
		"no tags to read": {
			at: pinned, offered: offer{newest, newest}, down: "Tags", says: errDown.Error(),
		},
	} {
		t.Run(name, func(t *testing.T) {
			from := source
			from.down = tt.down

			got, err := Run(t.Context(), tree.Files{file: uses(tt.at)},
				reportOf(dep(t, action, tt.at, tt.at, tt.offered)), from.lookups())
			if err != nil {
				t.Fatal(err)
			}

			judged(t, got, tt.rule, tt.says)

			want := map[string]string{}
			if tt.moves {
				want[file] = strings.Replace(uses(tt.offered.digest), "c: "+tt.offered.digest,
					"c: "+tt.at, 1)
			}

			if !maps.Equal(got.Written, want) {
				t.Errorf("Written = %q; want %q", got.Written, want)
			}
		})
	}
}

// judged fails unless every refusal of got is by rule and says says, or, when rule is
// empty and says is not, the pin could not be judged for that reason. Both empty, it
// fails on any of either.
func judged(t *testing.T, got *Result, rule, says string) {
	t.Helper()

	unjudged := says != "" && rule == ""
	if (len(got.Unjudged) > 0) != unjudged || (len(got.Refused) > 0) != (rule != "") {
		t.Errorf("Run = %+v; want rule %q, saying %q", got, rule, says)
	}

	if slices.ContainsFunc(got.Unjudged, func(why string) bool {
		return !strings.Contains(why, says)
	}) || slices.ContainsFunc(got.Refused, func(r Refusal) bool {
		return r.Rule != rule || !strings.Contains(r.Message, says)
	}) {
		t.Errorf("Run = %+v; want rule %q, saying %q", got, rule, says)
	}
}

// A pin at a commit of a branch moves only forward along it. One at a release's tag
// never does so, whatever the tag names now.
func TestRunBranches(t *testing.T) {
	const (
		file      = "a.yaml"
		purl      = "pkg:github/o/unreleased"
		main      = "main"
		released  = "v1.0.0"
		rewritten = "rewritten"
		both      = "both"

		offBranch = "not on branch main"
		isRelease = "release's tag"
	)

	// main is first, pinned, reported, head; rewritten replaced pinned with rewrite.
	var (
		first, pinned, reported = commitOf("1"), commitOf("2"), commitOf("3")
		head, rewrite, fork     = commitOf("4"), commitOf("5"), commitOf("6")
	)

	source := gitRepository{
		address: "https://github.com/o/unreleased",
		tags:    map[string]string{released: reported, both: reported},
		branches: map[string]string{
			main: head, rewritten: rewrite, both: head,
		},
		parents: map[string]string{
			pinned: first, reported: pinned, head: reported, rewrite: first, fork: pinned,
		},
	}

	for name, tt := range map[string]struct {
		at, commit, down string
		moves            bool
		rule, says       string
	}{
		"its head":                 {at: main, commit: head, moves: true},
		"a commit before its head": {at: main, commit: reported, moves: true},
		"a fork's commit":          {at: main, commit: fork, rule: RuleCommit, says: offBranch},
		"no commit":                {at: main, rule: RuleCommit, says: offBranch},
		"an older commit":          {at: main, commit: first, rule: RuleMoved, says: "is older"},
		"a branch rewritten":       {at: rewritten, commit: rewrite, rule: RuleMoved, says: rewritten},
		"its tag moved":            {at: released, commit: reported, rule: RuleMoved, says: isRelease},
		"a tag and a branch":       {at: both, commit: reported, rule: RuleMoved, says: isRelease},
		"no such branch":           {at: "gone", commit: reported, rule: RuleMoved, says: isRelease},
		"its tags unreachable":     {at: main, commit: head, down: "Commit", says: "look up tag main"},
		"its branches unreachable": {at: main, commit: head, down: "Branch", says: "look up branch main"},
		"its commits unreachable":  {at: main, commit: head, down: "Contains", says: "compare commits"},
	} {
		t.Run(name, func(t *testing.T) {
			from := source
			from.down = tt.down

			line := func(commit string) string {
				return "A: " + tt.at + "@sha1:" + commit + " # pin: " + purl + "\n"
			}

			got, err := Run(t.Context(), tree.Files{file: line(pinned)},
				reportOf(dep(t, purl, tt.at, pinned, offer{tt.at, tt.commit})), from.lookups())
			if err != nil {
				t.Fatal(err)
			}

			judged(t, got, tt.rule, tt.says)

			want := map[string]string{}
			if tt.moves {
				want[file] = line(tt.commit)
			}

			if !maps.Equal(got.Written, want) {
				t.Errorf("Written = %q; want %q", got.Written, want)
			}
		})
	}
}
