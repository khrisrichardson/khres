// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/toolchains/google/osv.dev/pkg/osv"
)

const (
	// prettierDir is the directory of an npm tool's lock the tests name.
	prettierDir = "toolchains/prettier/prettier/cmd/prettier"
	// ghsa1 and ghsa2 are vulnerability IDs the npm tests name.
	ghsa1 = "GHSA-1"
	ghsa2 = "GHSA-2"
)

// npmPackages reads each package the lock resolves from the npm registry, once,
// named by its path after the last node_modules/, scoped or nested, and leaves
// out the root, a link, and one resolved elsewhere.
func TestNpmPackages(t *testing.T) {
	const lock = `{"lockfileVersion": 3, "packages": {
		"": {"dependencies": {"prettier": "3.10.2"}},
		"node_modules/prettier": {"version": "3.10.2",
			"resolved": "https://registry.npmjs.org/prettier/-/prettier-3.10.2.tgz"},
		"node_modules/@scope/pkg": {"version": "1.0.0",
			"resolved": "https://registry.npmjs.org/@scope/pkg/-/pkg-1.0.0.tgz"},
		"node_modules/a/node_modules/katex": {"version": "0.16.47",
			"resolved": "https://registry.npmjs.org/katex/-/katex-0.16.47.tgz"},
		"node_modules/b/node_modules/katex": {"version": "0.16.47",
			"resolved": "https://registry.npmjs.org/katex/-/katex-0.16.47.tgz"},
		"node_modules/local": {"version": "1.0.0", "link": true, "resolved": "../local"},
		"node_modules/git": {"version": "1.0.0", "resolved": "git+https://example.com/git.git"}
	}}`

	got, err := npmPackages([]byte(lock))
	if err != nil {
		t.Fatal(err)
	}

	pkg := func(name, version string) osv.Package {
		return osv.Package{Ecosystem: osv.Npm, Name: name, Version: version}
	}

	want := []osv.Package{
		pkg("@scope/pkg", "1.0.0"), pkg("katex", "0.16.47"), pkg("prettier", "3.10.2"),
	}
	if !slices.Equal(got, want) {
		t.Errorf("npmPackages = %+v, want %+v", got, want)
	}

	if _, err = npmPackages([]byte(`{"lockfileVersion": 1, "dependencies": {}}`)); err == nil ||
		!strings.Contains(err.Error(), "npm 7") {
		t.Errorf("npmPackages of a version 1 lock = %v, want an error naming npm 7", err)
	}
}

// lockVerdict on npm findings names the tool by its lock's directory and says
// how its lock takes the fix, and ignores a crate's entry.
func TestLockVerdict_Npm(t *testing.T) {
	f := lockFinding{kind: npmKind, owner: prettierDir, id: ghsa1, dependency: "katex 0.16.47"}
	crate := accepted{Crate: prettierDir, IDs: []string{ghsa1}, Reason: why}

	err := lockVerdict(npmKind, []lockFinding{f}, []accepted{crate}, "run the overrides generator")
	for _, want := range []string{
		"npm " + prettierDir, ghsa1 + " in katex 0.16.47", "overrides generator",
	} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("lockVerdict = %v, want it to mention %q", err, want)
		}
	}

	npm := accepted{Npm: prettierDir, IDs: []string{ghsa1}, Reason: why}
	if err = lockVerdict(npmKind, []lockFinding{f}, []accepted{npm}, ""); err != nil {
		t.Errorf("lockVerdict with the ID accepted = %v, want nil", err)
	}
}

// prune drops an npm tool's ID its lock no longer has, and keeps one it has,
// without mistaking a crate's finding for the tool's.
func TestPrune_Npm(t *testing.T) {
	const input = `accepted:
- npm: ` + prettierDir + `
  ids:
  - ` + ghsa1 + `
  - ` + ghsa2 + `
  reason: |-
    Why.
`

	got, err := prune(input, nil, []lockFinding{
		{kind: npmKind, owner: prettierDir, id: ghsa1},
		{kind: crateKind, owner: prettierDir, id: ghsa2},
	})
	if err != nil {
		t.Fatal(err)
	}

	want := "accepted:\n- npm: " + prettierDir + "\n  ids:\n  - " + ghsa1 +
		"\n  reason: |-\n    Why.\n"
	if got != want {
		t.Errorf("prune =\n%s\nwant\n%s", got, want)
	}
}
