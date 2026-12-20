// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import "testing"

// skippedCheck is the skip the cases below name.
const skippedCheck = "talos-validate/next"

// templates is a stand-in the cases below read.
const templates = "omni:templates"

// TestStale checks that a skip is stale only when every Discovery its
// function reads finds something, and that the error names the skip and what
// each finds.
func TestStale(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		name  string
		found map[string][]string
		want  string
	}{
		{name: "reads no Discovery", found: map[string][]string{}},
		{name: "finds nothing", found: map[string][]string{templates: nil}},
		{
			name: "one of two finds nothing",
			found: map[string][]string{
				templates: {"clusters/a.yaml"}, "talos:fleets": {},
			},
		},
		{
			name: "every one finds something",
			found: map[string][]string{
				templates:      {"clusters/a.yaml", "clusters/b.yaml"},
				"talos:fleets": {"fleets/kustomization.yaml"},
			},
			want: "dagger.toml skips " + skippedCheck + ", but it would now run: " +
				"omni:templates finds 2 (clusters/a.yaml, clusters/b.yaml); " +
				"talos:fleets finds 1 (fleets/kustomization.yaml); remove the skip",
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			err := stale(skippedCheck, c.found)

			got := ""
			if err != nil {
				got = err.Error()
			}

			if got != c.want {
				t.Errorf("stale = %q, want %q", got, c.want)
			}
		})
	}
}
