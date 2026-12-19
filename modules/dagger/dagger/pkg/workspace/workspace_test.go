// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/tree"
)

func TestGenerated(t *testing.T) {
	attrs := `# Generated files.
**/dagger.gen.go linguist-generated=true
**/internal/dagger/** linguist-generated
docs/*.md text eol=lf
# commented linguist-generated
vendor/** linguist-vendored
x linguist-generated=false
go.sum linguist-generated
/dagger.lock linguist-generated
`

	want := []string{"**/dagger.gen.go", "**/internal/dagger/**", "**/go.sum", "dagger.lock"}
	if got := Generated(attrs); !slices.Equal(got, want) {
		t.Errorf("Generated = %q, want %q", got, want)
	}
}

// Generated reads back as include each pattern AttributesPattern writes.
func TestAttributesPattern(t *testing.T) {
	for _, include := range []string{"dagger.lock", "**/go.sum", "a/b.json", "**/internal/**"} {
		attrs := AttributesPattern(include) + " linguist-generated\n"
		if got := Generated(attrs); !slices.Equal(got, []string{include}) {
			t.Errorf("Generated(%q) = %q, want %q", attrs, got, include)
		}
	}
}

func TestModuleHome(t *testing.T) {
	for source, want := range map[string]string{
		"modules/o/r/cmd/transform/.dagger": "modules/o/r/cmd/transform",
		"modules/o/r/cmd/r":                 "modules/o/r/cmd/r",
	} {
		if got := declaration.DaggerModuleHome(source); got != want {
			t.Errorf("DaggerModuleHome(%q) = %q, want %q", source, got, want)
		}
	}
}

// The YAML files no generator writes are the .yaml files and then the .yml,
// but those .gitattributes marks linguist-generated, alone or by a directory.
func TestAuthoredYAMLIn(t *testing.T) {
	authored := []string{"a.yaml", "c/e.yaml", "c/d.yml"}

	source := tree.Files{
		declaration.Attributes: "gen.yaml linguist-generated\nout linguist-generated=true\n",
		"gen.yaml":             "",
		"out/b.yaml":           "",
		"c/f.json":             "",
	}
	for _, file := range authored {
		source[file] = ""
	}

	got, err := AuthoredYAMLIn(t.Context(), source)
	if err != nil || !slices.Equal(got, authored) {
		t.Errorf("AuthoredYAMLIn = %q, %v; want %q", got, err, authored)
	}

	delete(source, declaration.Attributes)

	want := []string{"a.yaml", "c/e.yaml", "gen.yaml", "out/b.yaml", "c/d.yml"}

	got, err = AuthoredYAMLIn(t.Context(), source)
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("AuthoredYAMLIn = %q, %v; want %q", got, err, want)
	}
}
