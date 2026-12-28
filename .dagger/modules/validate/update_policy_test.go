// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// A rule, or one name of a rule, that matches no pin is a finding of its own, and so
// is a policy that cannot be read. A policy whose every name matches a pin has none.
func TestUnmatchedRules(t *testing.T) {
	const pinned = "A: 1.0.0 # pin: pkg:npm/widget # kpt-set: " +
		"${https://www.npmjs.com/package/widget}\n"

	const required = "module example.com/a\n\nrequire (\n\texample.com/b v1.0.0\n" +
		"\texample.com/local v0.0.0\n)\n\nreplace example.com/local => ../local\n"

	rule := func(names string) string {
		return "- description: why\n  matchDepNames: [" + names + "]\n  allowedVersions: \"*\"\n"
	}

	for name, c := range map[string]struct {
		policy string
		wants  []string
	}{
		"every name matches": {policy: rule("pkg:npm/**")},
		"the last pin of a kind is gone": {
			policy: rule("pkg:cargo/**, pkg:npm/**"),
			wants:  []string{`"pkg:cargo/**" names no pin's package`},
		},
		"a requirement of a go.mod": {policy: rule("pkg:golang/example.com/b")},
		"a requirement read from a directory": {
			policy: rule("pkg:golang/example.com/local"),
			wants:  []string{`"pkg:golang/example.com/local" names no pin`},
		},
		"two rules": {
			policy: rule("pkg:cargo/**") + rule("pkg:npm/wigdet"),
			wants:  []string{`"pkg:cargo/**" names no pin`, `"pkg:npm/wigdet" names no pin`},
		},
		"a rule that states nothing": {
			policy: "- description: why\n  matchDepNames: [pkg:npm/**]\n",
			wants:  []string{"it states nothing"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			found, err := unmatchedRules(t.Context(), tree.Files{
				"env.yaml": pinned, "go.mod": required, updatePolicyFile: "packageRules:\n" + c.policy,
			})
			if err != nil {
				t.Fatal(err)
			}

			if len(found) != len(c.wants) {
				t.Fatalf("found %v, want %d", found, len(c.wants))
			}

			for i, want := range c.wants {
				if !strings.Contains(found[i].Message, want) || found[i].URI != updatePolicyFile {
					t.Errorf("found %v, want one of %s that says %q", found[i], updatePolicyFile, want)
				}
			}
		})
	}
}

// Without a policy, or with a pin nobody can read, the check cannot judge, which is an
// error and not a policy with nothing wrong.
func TestUnmatchedRules_CannotJudge(t *testing.T) {
	for name, files := range map[string]tree.Files{
		"no policy": {},
		"an unreadable pin": {
			"env.yaml": "A: 1.0.0 # pin: widget\n", updatePolicyFile: "packageRules: []\n",
		},
	} {
		t.Run(name, func(t *testing.T) {
			if found, err := unmatchedRules(t.Context(), files); err == nil {
				t.Errorf("found %v, want an error", found)
			}
		})
	}
}
