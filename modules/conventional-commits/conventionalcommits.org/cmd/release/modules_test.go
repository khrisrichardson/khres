// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"reflect"
	"testing"

	"github.com/khrisrichardson/khres/modules/conventional-commits/conventionalcommits.org/pkg/release"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// TestModulesAt reads the modules another repository can pin, and leaves out those kept to
// their own and a Go module that go get would not find by its directory.
func TestModulesAt(t *testing.T) {
	const repository = "example.com/o/r"

	source := tree.Files{
		"go.mod":                               "module example.com/o/r\n",
		"a/dagger-module.toml":                 "name = \"one\"\n",
		"a/go.mod":                             "module dagger/one\n",
		"b/go.mod":                             "module example.com/o/r/b\n",
		"b/c/.dagger/dagger-module.toml":       "name = \"two\"\n",
		"d/go.mod":                             "module example.com/o/r/elsewhere\n",
		"b/internal/e/go.mod":                  "module example.com/o/r/b/internal/e\n",
		"b/testdata/f/go.mod":                  "module example.com/o/r/b/testdata/f\n",
		"b/testdata/f/dagger-module.toml":      "name = \"one\"\n",
		".dagger/modules/g/dagger-module.toml": "name = \"three\"\n",
		".dagger/pkg/go.mod":                   "module example.com/o/r/.dagger/pkg\n",
	}

	got, err := modulesAt(t.Context(), source, repository)
	if err != nil {
		t.Fatal(err)
	}

	want := release.Modules{
		Dagger:    map[string]string{"a": "one", "b/c/.dagger": "two"},
		Libraries: []string{"b", "."},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("modulesAt = %+v, want %+v", got, want)
	}
}

// TestModulesAt_Unnamed fails on a Dagger module that nothing names.
func TestModulesAt_Unnamed(t *testing.T) {
	source := tree.Files{"a/dagger-module.toml": "[entrypoint]\nkind = \"dang\"\n"}
	if got, err := modulesAt(t.Context(), source, "example.com/o/r"); err == nil {
		t.Errorf("modulesAt = %+v, want an error", got)
	}
}

func TestCheckRepository(t *testing.T) {
	for repository, ok := range map[string]bool{
		"github.com/owner/name":         true,
		"git.example.com/a/group/name":  true,
		"owner/name":                    false,
		"github.com":                    false,
		"https://github.com/owner/name": false,
		"github.com/owner/name/":        false,
	} {
		if err := checkRepository(repository); (err == nil) != ok ||
			err != nil && !errors.Is(err, errRepository) {
			t.Errorf("checkRepository(%q) = %v, want ok %t", repository, err, ok)
		}
	}
}
