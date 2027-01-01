// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package host_test

import (
	"context"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks/host"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// writing returns listing's generator, writing what contents returns of what made held.
func writing(contents func(was string) string) *checks.Generator {
	g := listing()
	g.Edits = func(ctx context.Context, place checks.Place) (tree.Edits, error) {
		was := ""

		ok, err := place.Tree.Exists(ctx, made)
		if err == nil && ok {
			was, err = place.Tree.Contents(ctx, made)
		}

		return tree.Edits{tree.Write(made, contents(was))}, err
	}

	return g
}

// A generator that holds to every rule passes, and one that breaks a rule, or that no
// file shows anything of, fails by it.
func TestGeneratorRules(t *testing.T) {
	planted := tree.Files{good: "", bad: badWords, other: badWords}
	settled := tree.Files{good: "", bad: badWords, made: written}
	times := 0

	for name, c := range map[string]struct {
		generator *checks.Generator
		files     tree.Files
		says      string
	}{
		"holds to all":         {generator: listing(), files: planted},
		"nothing to change":    {listing(), settled, "changes nothing in these files"},
		"an undeclared output": {listing(tree.Write(other, "")), planted, "does not declare: " + other},
		"needs what Dagger does": {
			&checks.Generator{Name: "make/image", Needs: service}, planted, service,
		},
		"adds a line each time": {
			writing(func(was string) string { return was + "line\n" }), planted,
			"changes its own output when it runs again",
		},
		"writes something else each time": {
			writing(func(string) string {
				times++

				return strings.Repeat("x", times)
			}), planted, "something else to the same files",
		},
	} {
		err := host.TestGenerator(t.Context(), c.files, nil, c.generator)

		switch {
		case c.says == "" && err != nil:
			t.Errorf("%s: %v", name, err)
		case c.says != "" && (err == nil || !strings.Contains(err.Error(), c.says)):
			t.Errorf("%s: %v, want an error that says %q", name, err, c.says)
		}
	}
}
