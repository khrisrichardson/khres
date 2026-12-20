// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package discovery

import (
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration/model"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/tree"
)

func TestLiteral(t *testing.T) {
	for pattern, want := range map[string]bool{
		model.Config:                true,
		"docs/glossary.md":          true,
		".github/workflows":         true,
		"**/tool.yaml":              false,
		".github/workflows/*.yml":   false,
		"modules/[a-z]*/README.md":  false,
		"go:embed":                  false,
		"pins:transformers":         false,
		"":                          false,
		"docs/{glossary,index}.md":  false,
		"modules/dagger/dagger/pkg": true,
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

	source := tree.Files{model.Config: "", "mod/tool.yaml": "", "docs/glossary.md": ""}

	for _, tc := range []struct {
		name  string
		files model.Files
		fails string
	}{
		{name: "a file", files: model.Files{Inputs: []string{model.Config}}},
		{name: "a directory", files: model.Files{Inputs: []string{"docs"}}},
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
		err := Unmatched(t.Context(), source, map[string]model.Files{"gen": tc.files})

		switch {
		case tc.fails == "" && err != nil:
			t.Errorf("%s: %v", tc.name, err)
		case tc.fails != "" && (err == nil || !strings.Contains(err.Error(), tc.fails)):
			t.Errorf("%s: %v; want %q", tc.name, err, tc.fails)
		}
	}
}
