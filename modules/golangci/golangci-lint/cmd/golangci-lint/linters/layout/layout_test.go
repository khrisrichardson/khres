// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package layout_test

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/khrisrichardson/khres/modules/golangci/golangci-lint/cmd/golangci-lint/linters/layout"
)

// modules is the top-level directory each test names.
const modules = "modules"

func TestAnalyzer(t *testing.T) {
	a, err := layout.NewAnalyzer(
		layout.Settings{Directories: []string{modules, "docs", "clusters", ".github"}},
	)
	if err != nil {
		t.Fatal(err)
	}

	analysistest.Run(t, analysistest.TestData(), a, "library", "tagged")

	named, err := layout.NewAnalyzer(layout.Settings{
		Directories: []string{modules}, Repository: "github.com/owner/example",
	})
	if err != nil {
		t.Fatal(err)
	}

	analysistest.Run(t, analysistest.TestData(), named, "named")
}

func TestDirectories(t *testing.T) {
	for _, directories := range [][]string{nil, {""}, {"modules/x"}} {
		if _, err := layout.NewAnalyzer(layout.Settings{Directories: directories}); err == nil {
			t.Errorf("NewAnalyzer(%q) = nil error, want one", directories)
		}
	}

	if _, err := layout.NewAnalyzer(
		layout.Settings{Directories: []string{modules}, Repository: "/"},
	); err == nil {
		t.Error(`NewAnalyzer(Repository "/") = nil error, want one`)
	}
}
