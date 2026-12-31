// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package discovery

import (
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

const (
	glossaryFile  = "docs/glossary.md"
	docsDirectory = "docs"
	gonePath      = "gone.txt"
	// slugFile is a file whose path means another as a pattern.
	slugFile = "pages/[slug].md"
)

func TestLiteral(t *testing.T) {
	for pattern, want := range map[string]bool{
		model.Config:                           true,
		glossaryFile:                           true,
		".github/workflows":                    true,
		"**/tool.yaml":                         false,
		".github/workflows/*.yml":              false,
		"modules/[a-z]*/README.md":             false,
		"go:embed":                             false,
		"pins:transformers":                    false,
		"":                                     false,
		"!" + glossaryFile:                     false,
		"docs/{glossary,index}.md":             false,
		"modules/khrisrichardson/khres/engine": true,
		`pages/\[slug\].md`:                    true,
		`pages/\[slug\]/*.md`:                  false,
	} {
		if got := Literal(pattern); got != want {
			t.Errorf("Literal(%q) = %v; want %v", pattern, got, want)
		}
	}
}

// A literal path a declaration reads, or marks its output's directories by,
// is in the tree, or fails naming both; a glob, a stand-in and what an output
// writes are not held to it.
func TestUnmatched(t *testing.T) {
	t.Parallel()

	source := tree.Files{
		model.Config: "", "mod/tool.yaml": "", glossaryFile: "", slugFile: "", "docs/s.md": "",
	}

	for _, tc := range []struct {
		name  string
		files model.Files
		fails string
	}{
		{name: "a file", files: model.Files{Inputs: []string{model.Config}}},
		{name: "a directory", files: model.Files{Inputs: []string{docsDirectory}}},
		{name: "a file named as a pattern", files: model.Files{Inputs: []string{tree.Exactly(slugFile)}}},
		{
			name:  "a moved file named as a pattern",
			files: model.Files{Inputs: []string{tree.Exactly("docs/[s].md")}},
			fails: "gen names docs/[s].md, which is not there",
		},
		{name: "a glob that matches nothing", files: model.Files{Inputs: []string{"**/*.yml"}}},
		{name: "a stand-in", files: model.Files{Inputs: []string{"go:embed"}}},
		{
			name:  "a moved file",
			files: model.Files{Inputs: []string{model.Config, "docs/terms.md"}},
			fails: "gen names docs/terms.md, which is not there",
		},
		{
			name: "a beside that is gone",
			files: model.Files{Outputs: []model.Output{{
				Kind: model.Exclusive, Paths: []string{"main.go"}, Beside: "mod/record.yaml",
			}}},
			fails: "gen names mod/record.yaml, which is not there",
		},
		{
			name: "an output yet to be written",
			files: model.Files{Outputs: []model.Output{{
				Kind: model.Exclusive, Paths: []string{"notes.txt"},
			}}},
		},
	} {
		_, missing, err := Unmatched(t.Context(), source, map[string]model.Files{"gen": tc.files})
		if err == nil && len(missing) > 0 {
			err = missing[0]
		}

		switch {
		case tc.fails == "" && err != nil:
			t.Errorf("%s: %v", tc.name, err)
		case tc.fails != "" && (err == nil || !strings.Contains(err.Error(), tc.fails)):
			t.Errorf("%s: %v; want %q", tc.name, err, tc.fails)
		}
	}
}

// Unmatched returns each literal path the declarations name, once each, in
// order, and each that is gone, with the declaration that names it.
func TestUnmatchedNamed(t *testing.T) {
	t.Parallel()

	source := tree.Files{model.Config: "", glossaryFile: ""}
	declared := map[string]model.Files{
		"one": {Inputs: []string{docsDirectory, model.Config, "**/*.md"}},
		"two": {Inputs: []string{model.Config, gonePath}},
	}

	named, missing, err := Unmatched(t.Context(), source, declared)
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{model.Config, docsDirectory, gonePath}; !slices.Equal(named, want) {
		t.Errorf("named = %v, want %v", named, want)
	}

	if want := []MissingPathError{{"two", gonePath}}; !slices.Equal(missing, want) {
		t.Errorf("missing = %v, want %v", missing, want)
	}
}
