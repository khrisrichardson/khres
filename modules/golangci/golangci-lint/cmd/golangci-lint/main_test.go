// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import "testing"

// The config builds each package directory of linters/, at any depth, as a
// plugin of the one linters module, and leaves out internal/, testdata/, test
// files and the module's own root.
func TestCustomConfig(t *testing.T) {
	const want = `version: v2.15.0
name: golangci-lint
destination: ./out
plugins:
  - module: ` + linters + `
    import: ` + linters + `/dagger/doc
    path: ./linters
  - module: ` + linters + `
    import: ` + linters + `/dagger/kind
    path: ./linters
  - module: ` + linters + `
    import: ` + linters + `/naming
    path: ./linters
`

	files := []string{
		"dagger/doc/doc.go", "dagger/doc/doc_test.go",
		"dagger/doc/testdata/src/a/a.go",
		"dagger/kind/kind.go", "dagger/kind/reads.go",
		"internal/analysis/analysis.go",
		"naming/naming.go", "naming/testdata/src/util/p.go",
		"only/only_test.go", "tools.go",
	}
	if got, err := customConfig("v2.15.0", files); err != nil || got != want {
		t.Errorf("customConfig() =\n%s, %v\nwant\n%s", got, err, want)
	}
}
