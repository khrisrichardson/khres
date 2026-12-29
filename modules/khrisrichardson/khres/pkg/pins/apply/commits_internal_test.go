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
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
)

// commitOf returns a commit whose object ID is c repeated.
func commitOf(c string) string { return strings.Repeat(c, 40) }

// gitRepository is a Git repository at its address: what its tags and its branches name,
// and the parent of each commit it serves.
type gitRepository struct {
	address        string
	tags, branches map[string]string
	parents        map[string]string
	// gone are the paths a commit no longer has, by commit.
	gone map[string][]string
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
		Uses: func(_ context.Context, url, commit, path string) (bool, error) {
			if r.down == "Uses" || url != r.address {
				return false, errDown
			}

			return !slices.Contains(r.gone[commit], path), nil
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

// modules is the purl of a repository of Dagger modules, at modulesAddress.
const (
	modules        = "pkg:github/o/modules"
	modulesAddress = "https://github.com/o/modules"
)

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

// A Dagger module moves by its commit as an Action does, and only to a release that still
// has it at its path: one that moved is named, and none of its repository's pins move.
func TestRunModules(t *testing.T) {
	const (
		file   = "dagger.toml"
		lint   = "modules/lint"
		format = "modules/format"
	)

	pinned, newest := commitOf("1"), commitOf("2")

	installs := func(commit string) string {
		return "[modules.format] # why\nsource = 'github.com/o/modules/" + format + "@" + commit +
			"' # pin: " + modules + "\n\n[modules.lint]\nsource = \"github.com/o/modules/" + lint + "@" +
			commit + "\" # pin: " + modules + "\n[modules.root]\nsource = \"github.com/o/modules@" + commit +
			"\" # pin: " + modules + "\n"
	}

	for name, tt := range map[string]struct {
		gone       []string
		down       string
		rule, says string
	}{
		"each still there": {},
		"one gone": {
			gone: []string{lint}, rule: RulePath,
			says: "v2.0.0 of " + modules + ", commit " + newest + ", has no GitHub Action, workflow or " +
				"Dagger module at " + lint + ":",
		},
		"two gone":        {gone: []string{lint, format}, rule: RulePath, says: format + " and " + lint},
		"no path to read": {down: "Uses", says: "look up " + format + " in v2.0.0"},
	} {
		t.Run(name, func(t *testing.T) {
			source := gitRepository{
				address: modulesAddress, down: tt.down,
				tags: map[string]string{"v1.0.0": pinned, "v2.0.0": newest},
				gone: map[string][]string{newest: tt.gone},
			}

			got, err := Run(t.Context(), tree.Files{file: installs(pinned)},
				reportOf(dep(t, modules, pinned, pinned, offer{newest, newest})), source.lookups())
			if err != nil {
				t.Fatal(err)
			}

			judged(t, got, tt.rule, tt.says)

			want := map[string]string{}
			if tt.says == "" {
				want[file] = installs(newest)
			}

			if !maps.Equal(got.Written, want) {
				t.Errorf("Written = %q; want %q", got.Written, want)
			}
		})
	}
}

// A module at a commit of a branch, which its marker names, moves along that branch alone,
// and only to a commit that still has it.
func TestRunModuleBranch(t *testing.T) {
	const (
		file   = "dagger.toml"
		branch = "fork-v1.0.0"
	)

	pinned, head := commitOf("1"), commitOf("2")

	installs := func(commit string) string {
		return "a = \"github.com/o/modules/b@" + commit + "\" # pin: " + modules + "@" + branch + "\n"
	}

	for name, tt := range map[string]struct {
		offered    offer
		gone       []string
		rule, says string
	}{
		"its head": {offered: offer{branch, head}},
		"one that lacks it": {
			offered: offer{branch, head}, gone: []string{"b"}, rule: RulePath, says: "at b:",
		},
		"to a tag": {
			offered: offer{"fork-v1.1.0", head}, rule: RuleOrder, says: "at a commit of branch " + branch,
		},
	} {
		t.Run(name, func(t *testing.T) {
			source := gitRepository{
				address: modulesAddress, tags: map[string]string{"fork-v1.1.0": head},
				branches: map[string]string{branch: head}, parents: map[string]string{head: pinned},
				gone: map[string][]string{head: tt.gone},
			}

			got, err := Run(t.Context(), tree.Files{file: installs(pinned)},
				reportOf(dep(t, modules, branch, pinned, tt.offered)), source.lookups())
			if err != nil {
				t.Fatal(err)
			}

			judged(t, got, tt.rule, tt.says)

			want := map[string]string{}
			if tt.says == "" {
				want[file] = installs(head)
			}

			if !maps.Equal(got.Written, want) {
				t.Errorf("Written = %q; want %q", got.Written, want)
			}
		})
	}
}

// A newer commit of a branch that waits for approval is named, since the branch stays.
func TestRunBranchApproval(t *testing.T) {
	const why = "a person moves it"

	pinned, head := commitOf("1"), commitOf("2")

	got, err := Run(t.Context(), tree.Files{
		"a.yaml": "a: main@sha1:" + pinned + " # pin: " + modules + "\n",
	}, reportOf(dep(t, modules, "main", pinned, offer{"main", head})), &Lookups{
		Approval: func([]marker.Pin) string { return why },
	})
	if err != nil {
		t.Fatal(err)
	}

	want := "a: main at " + head + " waits: " + why
	if len(got.Held) != 1 || got.Held[0].Message != want || len(got.Written) != 0 {
		t.Errorf("Run = %+v; want it held, saying %q", got, want)
	}
}

// Without a lookup of paths, none is asked for.
func TestRunModulesUnasked(t *testing.T) {
	source := gitRepository{
		address: modulesAddress,
		tags:    map[string]string{"v1.0.0": commitOf("1"), "v2.0.0": commitOf("2")},
	}
	ask := source.lookups()
	ask.Uses = nil

	got, err := Run(t.Context(), tree.Files{
		"dagger.toml": "a = \"github.com/o/modules/b@" + commitOf("1") + "\" # pin: " + modules + "\n",
	}, reportOf(
		dep(t, modules, commitOf("1"), commitOf("1"), offer{commitOf("2"), commitOf("2")}),
	), ask)
	if err != nil || len(got.Written) != 1 {
		t.Errorf("Run = %+v, %v; want the pin moved", got, err)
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
