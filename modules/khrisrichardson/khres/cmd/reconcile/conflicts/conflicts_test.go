// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package conflicts_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"

	"dagger/reconcile/conflicts"
)

// broken is a tree whose Matching fails.
type broken struct{ tree.Files }

// errBroken is why.
var errBroken = errors.New("broken")

// Matching fails.
func (broken) Matching(context.Context, []string) ([]string, error) { return nil, errBroken }

// writes returns a declaration that writes the files that match glob, whole.
func writes(glob string) model.Files {
	return model.Files{Outputs: []declaration.Output{{
		Kind: declaration.Exclusive, Paths: []string{glob},
	}}}
}

// Judge examines each file a generator claims, and finds each that two claim, at it. It
// examines the workspace's configuration where none claims a file.
func TestJudge(t *testing.T) {
	const first, second, one = "a.txt", "b.txt", "m/one"

	source := tree.Files{first: "", second: "", "c.md": ""}

	for name, tc := range map[string]struct {
		generators ownership.Declarations
		examined   []string
		want       []checks.Finding
	}{
		"apart": {
			ownership.Declarations{one: writes(first), "m/two": writes(second)},
			[]string{first, second},
			nil,
		},
		"two on one file": {
			ownership.Declarations{one: writes("*.txt"), "m/two": writes(second)},
			[]string{first, second},
			[]checks.Finding{{
				URI: second, Rule: "claims-conflict",
				Message: "m/one and m/two both write b.txt whole",
			}},
		},
		"no generator": {nil, []string{declaration.Config}, nil},
		"none of a generator's files there": {
			ownership.Declarations{one: writes("*.go")}, []string{declaration.Config}, nil,
		},
	} {
		got, err := conflicts.Judge(t.Context(), source, tc.generators)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		if !slices.Equal(got.Examined, tc.examined) {
			t.Errorf("%s: it examined %q, want %q", name, got.Examined, tc.examined)
		}

		if !slices.Equal(got.Found, tc.want) {
			t.Errorf("%s: it found %+v, want %+v", name, got.Found, tc.want)
		}
	}
}

// Claims that can't be read are no verdict.
func TestJudgeFails(t *testing.T) {
	got, err := conflicts.Judge(t.Context(), broken{},
		ownership.Declarations{"m/one": writes("*.txt")})
	if !errors.Is(err, errBroken) {
		t.Errorf("Judge = %+v, %v; want %v", got, err, errBroken)
	}
}
