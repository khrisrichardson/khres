// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package docs_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"

	"dagger/transform/docs"
)

const (
	readme = "README.md"
	// readmes matches every README.
	readmes = "**/README.md"
	// record is a decision record, and records the table that lists it from the
	// root.
	record  = "docs/decisions/0001-one.md"
	records = "- [1. One](" + record + ")\n"
)

// between returns body between the markers of the table name.
func between(name, body string) string {
	return "<!-- BEGIN " + name + " -->\n" + body + "<!-- END " + name + " -->\n"
}

// library returns a tree with a project whose library is one package, and its
// README with an empty library table.
func library() tree.Files {
	return tree.Files{
		"modules/o/r/README.md":  between("library", ""),
		"modules/o/r/go.mod":     "module example.com/r\n\ngo 1.26.0\n",
		"modules/o/r/pkg/a/a.go": "// Package a reads things.\npackage a\n",
	}
}

// Edits writes the tables of the hand-written files alone, asks nothing no
// table shows, and names each file with a table, one that is up to date too.
func TestEdits(t *testing.T) {
	source := tree.Files{
		".gitattributes":      "gen/README.md linguist-generated\n",
		readme:                "# A\n" + between("decisions", ""),
		"gen/README.md":       between("decisions", ""),
		"none/README.md":      "No table.\n",
		"docs/list.md":        between("decisions", "\n- [1. One](decisions/0001-one.md)\n\n"),
		record:                "# 1. One\n",
		"docs/decisions/x.md": "No record.\n",
	}

	edits, tabled, err := docs.Edits(
		t.Context(), source, []string{readmes, "docs/*.md"}, &docs.Answers{},
	)
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{readme, "docs/list.md"}; !slices.Equal(tabled, want) {
		t.Errorf("the files with a table are %q, want %q", tabled, want)
	}

	if len(edits) != 1 || edits[0].Path != readme || !strings.Contains(edits[0].Contents, records) {
		t.Errorf("Edits = %+v, want the decisions in %s alone", edits, readme)
	}
}

// What the tree does not say, Edits asks, naming the Go module it asks of.
func TestEditsAsks(t *testing.T) {
	source := library()
	source[readme] = between("vulnerabilities", "")

	var asked []string

	answers := &docs.Answers{
		Accepted: func(context.Context) (string, error) { return "none accepted\n", nil },
		Packages: func(_ context.Context, dir string) (string, error) {
			asked = append(asked, dir)

			return `{"ImportPath":"example.com/r/pkg/a","Module":{"Main":true},` +
				`"Deps":["dagger.io/dagger"]}`, nil
		},
	}

	edits, _, err := docs.Edits(t.Context(), source, []string{readmes}, answers)
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{"modules/o/r"}; !reflect.DeepEqual(asked, want) {
		t.Errorf("it asked for the packages of %q, want %q", asked, want)
	}

	written := map[string]string{}
	for _, e := range edits {
		written[e.Path] = e.Contents
	}

	for file, want := range map[string]string{
		readme:                  "none accepted\n",
		"modules/o/r/README.md": "| [`pkg/a`](pkg/a) | Reads things | no |\n",
	} {
		if !strings.Contains(written[file], want) {
			t.Errorf("%s holds %q, want %q in it", file, written[file], want)
		}
	}
}

// A table no one builds, and an answer that fails, fail the file by its name.
func TestEditsFail(t *testing.T) {
	refused := errors.New("refused")
	answers := &docs.Answers{
		Accepted: func(context.Context) (string, error) { return "", refused },
		Packages: func(context.Context, string) (string, error) { return "", refused },
	}

	for name, source := range map[string]tree.Files{
		"no table is named other":                   {readme: between("other", "")},
		"region vulnerabilities: refused":           {readme: between("vulnerabilities", "")},
		"list the packages of modules/o/r: refused": library(),
	} {
		_, _, err := docs.Edits(t.Context(), source, []string{readmes}, answers)
		if err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("Edits = %v, want an error that says %q", err, name)
		}
	}
}
