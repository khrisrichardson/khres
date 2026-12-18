// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package layout

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// modules is the top-level directory each test names.
const modules = "modules"

func TestAnalyzer(t *testing.T) {
	// The packages analysistest loads inherit GOFLAGS, and coverage
	// instrumentation would add an import the GOPATH-style testdata cannot
	// resolve; see daggerdoc's test.
	t.Setenv("GOFLAGS", "")

	a, err := NewAnalyzer(Settings{Directories: []string{modules, "docs", "clusters", ".github"}})
	if err != nil {
		t.Fatal(err)
	}

	analysistest.Run(t, analysistest.TestData(), a, "library", "tagged")

	named, err := NewAnalyzer(Settings{
		Directories: []string{modules}, Repository: "github.com/owner/example",
	})
	if err != nil {
		t.Fatal(err)
	}

	analysistest.Run(t, analysistest.TestData(), named, "named")
}

func TestDirectories(t *testing.T) {
	for _, directories := range [][]string{nil, {""}, {"modules/x"}} {
		if _, err := NewAnalyzer(Settings{Directories: directories}); err == nil {
			t.Errorf("NewAnalyzer(%q) = nil error, want one", directories)
		}
	}

	if _, err := NewAnalyzer(Settings{Directories: []string{modules}, Repository: "/"}); err == nil {
		t.Error(`NewAnalyzer(Repository "/") = nil error, want one`)
	}
}
