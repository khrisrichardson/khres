// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package apply

import (
	"context"
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
)

// A pin that waits for approval stays, with each version it is offered held, and its
// source is not asked. One with nothing to move to waits for nothing.
func TestRunApproval(t *testing.T) {
	const why = "a step moves it"

	for name, c := range map[string]struct {
		why     string
		offers  []offer
		held    []string
		written int
	}{
		"waits": {
			why,
			[]offer{{vitestPatch, ""}, {vitestMinor, ""}},
			[]string{vitestPatch, vitestMinor},
			0,
		},
		"needs none":    {"", []offer{{vitestPatch, ""}}, nil, 1},
		"is up to date": {why, nil, nil, 0},
	} {
		t.Run(name, func(t *testing.T) {
			asked := false
			ask := &Lookups{
				Approval: func([]marker.Pin) string { return c.why },
				Versions: map[string]ReadVersion{
					"pkg:npm/": func(context.Context, string, string) (Standing, error) {
						asked = true

						return Standing{}, nil
					},
				},
			}

			got, err := Run(t.Context(),
				tree.Files{vitestFile: "V: " + vitestAt + " # pin: " + vitest + "\n"},
				reportOf(dep(t, vitest, vitestAt, "", c.offers...)), ask)
			if err != nil {
				t.Fatal(err)
			}

			var held []Refusal
			for _, version := range c.held {
				held = append(held, Refusal{
					File: vitestFile, Line: 1, Rule: RuleApproval, Message: "V: " + version + " waits: " + why,
				})
			}

			if !slices.Equal(got.Held, held) || len(got.Written) != c.written || asked != (c.written > 0) {
				t.Errorf("Held = %+v, Written = %v, asked = %v; want %+v and %d written", got.Held,
					got.Written, asked, held, c.written)
			}

			ended(t, got, true, "", "")
		})
	}
}
