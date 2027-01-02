// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
)

// A rule, or one name of a rule, that matches no pin is a finding of its own, and so
// is a policy that cannot be read. A policy whose every name matches a pin has none.
func TestUnmatchedRules(t *testing.T) {
	const pinned = "A: 1.0.0 # pin: pkg:npm/widget # kpt-set: " +
		"${https://www.npmjs.com/package/widget}\n"

	const required = "module example.com/a\n\nrequire (\n\texample.com/b v1.0.0\n" +
		"\texample.com/local v0.0.0\n\texample.com/c v1.0.0 // indirect\n)\n\n" +
		"replace example.com/local => ../local\n"

	rule := func(names string) string {
		return "- description: why\n  matchDepNames: [" + names + "]\n  allowedVersions: \"*\"\n"
	}

	for name, c := range map[string]struct {
		rules string
		wants []string
	}{
		"every name matches": {rules: rule("pkg:npm/**")},
		"the last pin of a kind is gone": {
			rules: rule("pkg:cargo/**, pkg:npm/**"),
			wants: []string{`"pkg:cargo/**" names no pin's package`},
		},
		"a requirement of a go.mod": {rules: rule("pkg:golang/example.com/b")},
		"an indirect requirement":   {rules: rule("pkg:golang/example.com/c")},
		"a requirement read from a directory": {
			rules: rule("pkg:golang/example.com/local"),
			wants: []string{`"pkg:golang/example.com/local" names no pin`},
		},
		"two rules": {
			rules: rule("pkg:cargo/**") + rule("pkg:npm/wigdet"),
			wants: []string{`"pkg:cargo/**" names no pin`, `"pkg:npm/wigdet" names no pin`},
		},
		"a rule that states nothing": {
			rules: "- description: why\n  matchDepNames: [pkg:npm/**]\n",
			wants: []string{"it states nothing"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			found, err := unmatchedRules(t.Context(), tree.Files{
				"tools.yaml": pinned, "go.mod": required, policy.File: "packageRules:\n" + c.rules,
			})
			if err != nil {
				t.Fatal(err)
			}

			if len(found) != len(c.wants) {
				t.Fatalf("found %v, want %d", found, len(c.wants))
			}

			for i, want := range c.wants {
				if !strings.Contains(found[i].message, want) || found[i].uri != policy.File {
					t.Errorf("found %v, want one of %s that says %q", found[i], policy.File, want)
				}
			}
		})
	}
}

// Without a policy, or with a pin nobody can read, the check cannot judge, which is an
// error and not a policy with nothing wrong.
func TestUnmatchedRules_CannotJudge(t *testing.T) {
	const least = "packageRules: []"

	for name, c := range map[string]struct {
		files tree.Files
		says  string
	}{
		// What to write is in the error, since it is the first a new workspace sees.
		"no policy": {tree.Files{}, "there is no " + policy.File + `, so every pin moves to ` +
			`patches only: write one, which needs no more than "` + least + `"`},
		"an unreadable pin": {tree.Files{
			"tools.yaml": "A: 1.0.0 # pin: widget\n", policy.File: least + "\n",
		}, "tools.yaml: line 1"},
	} {
		t.Run(name, func(t *testing.T) {
			found, err := unmatchedRules(t.Context(), c.files)
			if err == nil || !strings.Contains(err.Error(), c.says) {
				t.Errorf("found %v, %v, want an error that says %q", found, err, c.says)
			}
		})
	}

	found, err := unmatchedRules(t.Context(), tree.Files{policy.File: least + "\n"})
	if err != nil || len(found) > 0 {
		t.Errorf("the least policy has %v, %v, want nothing wrong", found, err)
	}
}

// The receipt says that the checksum database is off beside what else is wrong with the
// policy, and a policy that can't be read is a finding, with no such note.
func TestJudgePolicy_SumDBOff(t *testing.T) {
	const unmatched = "packageRules:\n- description: a\n  matchDepNames: [pkg:npm/absent]\n" +
		"  allowedVersions: '*'\n"

	for contents, want := range map[string]struct {
		found int
		noted bool
	}{
		"env: {GOSUMDB: off}\n":             {0, true},
		"env: {GOSUMDB: off}\n" + unmatched: {1, true},
		unmatched:                           {1, false},
		"env: {GOSUMDB: planted}\n":         {1, false},
	} {
		run := outcome.NewRun("planted", "")
		if err := judgePolicy(t.Context(), run, tree.Files{policy.File: contents}, nil); err != nil {
			t.Fatal(err)
		}

		if len(run.Results) != want.found || (notes(run) != "") != want.noted {
			t.Errorf("the policy %q: %d findings and the notes %q; want %d, and a note: %t", contents,
				len(run.Results), notes(run), want.found, want.noted)
		}
	}
}
