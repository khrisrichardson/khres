// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package checks_test

import (
	"context"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// TestEditsIn checks that a generator gives its edits of what the place holds, or
// says why it has none.
func TestEditsIn(t *testing.T) {
	copied := func(ctx context.Context, place checks.Place) (tree.Edits, error) {
		contents, err := place.Tree.Contents(ctx, "from")

		return tree.Edits{tree.Write("to", contents)}, err
	}
	writes := model.Files{Outputs: []model.Output{{Paths: []string{"to"}}}}
	collected := writes
	collected.Collection = "test:items"

	for name, tc := range map[string]struct {
		generator checks.Generator
		fails     string
	}{
		"edits":        {checks.Generator{Files: writes, Edits: copied}, ""},
		"neither":      {checks.Generator{Files: writes}, "makes no edits"},
		"both":         {checks.Generator{Files: writes, Edits: copied, Needs: service}, "yet needs"},
		"needs Dagger": {checks.Generator{Needs: service}, "it needs " + service},
		"no outputs":   {checks.Generator{Edits: copied}, "what it writes"},
		"a collection": {checks.Generator{Files: collected, Edits: copied}, "a collection"},
	} {
		tc.generator.Name = "make/to"

		edits, err := tc.generator.EditsIn(t.Context(), checks.Place{Tree: tree.Files{"from": "x"}})

		switch {
		case tc.fails == "":
			if err != nil || len(edits) != 1 || edits[0] != tree.Write("to", "x") {
				t.Errorf("%s: got %v, %v; want to written", name, edits, err)
			}
		case err == nil || !strings.Contains(err.Error(), tc.fails) || edits != nil:
			t.Errorf("%s: got %v, %v; want an error with %q", name, edits, err, tc.fails)
		}
	}

	nameless := checks.Generator{Files: writes, Edits: copied}
	if err := nameless.Valid(); err == nil || !strings.Contains(err.Error(), unnamed) {
		t.Errorf("a generator with no name: got %v, want an error with %q", err, unnamed)
	}
}
