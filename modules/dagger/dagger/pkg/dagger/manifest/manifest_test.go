// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package manifest_test

import (
	"maps"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/manifest"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// Each manifest names its directory, the root's included, and a key Dagger
// adds beside the name changes nothing.
func TestNames(t *testing.T) {
	t.Parallel()

	got, err := manifest.Names(t.Context(), tree.Files{
		manifest.File:                  `name = "root"`,
		"modules/a/" + manifest.File:   "name = \"a\"\nengineVersion = \"v1\"\n",
		"modules/a/main.go":            "package main\n",
		"modules/b/c/" + manifest.File: `name = "c"`,
	})
	if err != nil {
		t.Fatal(err)
	}

	want := map[string]string{".": "root", "modules/a": "a", "modules/b/c": "c"}
	if !maps.Equal(got, want) {
		t.Errorf("Names() = %v, want %v", got, want)
	}
}

// A manifest with no name, one that does not parse, and two modules that
// share a name are each an error that names the files.
func TestNamesRefused(t *testing.T) {
	t.Parallel()

	for name, c := range map[string]struct {
		files tree.Files
		want  string
	}{
		"unnamed": {
			tree.Files{"a/" + manifest.File: `sdk = "go"`}, "a/" + manifest.File + " names no module",
		},
		"unparsed": {
			tree.Files{"a/" + manifest.File: `name = `}, "a/" + manifest.File + " names no module",
		},
		"shared": {
			tree.Files{"a/" + manifest.File: `name = "x"`, "b/" + manifest.File: `name = "x"`},
			"a and b are both named x",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := manifest.Names(t.Context(), c.files)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("Names() error = %v, want one containing %q", err, c.want)
			}
		})
	}
}
