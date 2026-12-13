// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import "testing"

// The config builds each package directory of linters/ as a plugin of the one
// linters module, and leaves out internal/ and the module's files.
func TestCustomConfig(t *testing.T) {
	const want = `version: v2.15.0
name: golangci-lint
destination: ./out
plugins:
  - module: ` + linters + `
    import: ` + linters + `/daggerdoc
    path: ./linters
  - module: ` + linters + `
    import: ` + linters + `/daggerkind
    path: ./linters
`

	entries := []string{"daggerdoc/", "daggerkind/", "go.mod", "go.sum", "internal/"}
	if got, err := customConfig("v2.15.0", entries); err != nil || got != want {
		t.Errorf("customConfig() =\n%s, %v\nwant\n%s", got, err, want)
	}
}
