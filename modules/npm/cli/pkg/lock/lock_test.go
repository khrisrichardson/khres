// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package lock_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
	"github.com/khrisrichardson/khres/modules/npm/cli/pkg/lock"
)

// first is the version most of these tests lock a package at, and plain and scoped the
// packages.
const (
	first  = "1.0.0"
	plain  = "real"
	scoped = "@scope/real"
)

// lockOf returns a lock of entries, the members of its packages section.
func lockOf(entries string) string {
	return `{"lockfileVersion": 3, "packages": {` + entries + `}}`
}

// In reads every lock but that of an installed package, whatever directory it is under, with
// the .npmrc beside it alone.
func TestIn(t *testing.T) {
	entry := lockOf(`"node_modules/real": {"version": "1.0.0"}`)

	got, err := lock.In(t.Context(), tree.Files{
		"b/package-lock.json": entry, "b/.npmrc": "registry=https://npm.example.com/",
		"node_modules/x/package-lock.json": entry, "package-lock.json": entry,
		"b/node_modules/x/package-lock.json": entry, "my_node_modules/package-lock.json": entry,
		"b/c/package-lock.json": entry, "node_modules/x/.npmrc": "registry=https://npm.example.com/",
	})
	if err != nil {
		t.Fatal(err)
	}

	want := map[string]bool{ // by lock, whether the package is from npm's own registry
		"b/c/package-lock.json": true, "b/package-lock.json": false,
		"my_node_modules/package-lock.json": true, "package-lock.json": true,
	}
	if len(got) != len(want) {
		t.Errorf("In read %+v, want the locks of %v", got, want)
	}

	for _, l := range got {
		npms, ok := want[l.File]
		if !ok || npms != (len(l.Packages) == 1) || npms == (len(l.Elsewhere) == 1) {
			t.Errorf("%s: %+v, want its package from npm's own registry: %t", l.File, l, npms)
		}
	}
}

// Each package that the lock resolves from a registry is read once, named by its path after
// the last node_modules/, in order, and links and Git repositories are left out.
func TestIn_Packages(t *testing.T) {
	const contents = `
		"": {"dependencies": {"prettier": "3.10.2"}},
		"node_modules/prettier": {"version": "3.10.2",
			"resolved": "https://registry.npmjs.org/prettier/-/prettier-3.10.2.tgz"},
		"node_modules/@scope/pkg": {"version": "1.0.0",
			"resolved": "https://registry.npmjs.org/@scope/pkg/-/pkg-1.0.0.tgz"},
		"node_modules/a/node_modules/katex": {"version": "0.16.47",
			"resolved": "https://registry.npmjs.org/katex/-/katex-0.16.47.tgz"},
		"node_modules/b/node_modules/katex": {"version": "0.16.47",
			"resolved": "https://registry.npmjs.org/katex/-/katex-0.16.47.tgz"},
		"node_modules/katex": {"version": "0.16.9"},
		"node_modules/local": {"version": "1.0.0", "link": true, "resolved": "../local"},
		"node_modules/own": {"version": "2.0.0", "resolved": "https://npm.example.com/own.tgz"},
		"node_modules/a/node_modules/own": {"version": "2.0.0",
			"resolved": "https://npm.example.com/own.tgz"},
		"node_modules/first": {"version": "2.0.0", "resolved": "https://npm.example.com/f.tgz"},
		"node_modules/git": {"version": "1.0.0", "resolved": "git+https://example.com/git.git"}`

	got, err := lock.In(t.Context(), tree.Files{lock.File: lockOf(contents)})
	if err != nil || len(got) != 1 {
		t.Fatalf("In = %+v, %v; want one lock", got, err)
	}

	want := []lock.Package{
		{Name: "@scope/pkg", Version: first},
		{Name: "katex", Version: "0.16.47"},
		{Name: "katex", Version: "0.16.9"},
		{Name: "prettier", Version: "3.10.2"},
	}
	if !slices.Equal(got[0].Packages, want) {
		t.Errorf("Packages = %+v, want %+v", got[0].Packages, want)
	}

	want = []lock.Package{{Name: "first", Version: "2.0.0"}, {Name: "own", Version: "2.0.0"}}
	if !slices.Equal(got[0].Elsewhere, want) {
		t.Errorf("Elsewhere = %+v, want %+v", got[0].Elsewhere, want)
	}
}

// A lock of a version that is not known is refused by its version, though its packages look
// the same, and so is what is no lock, each by its file.
func TestIn_Refused(t *testing.T) {
	const packages = `"packages": {"node_modules/a": {"version": "1.0.0"}}}`

	for _, version := range []string{"2", "3"} {
		got, err := lock.In(t.Context(), tree.Files{
			lock.File: `{"lockfileVersion": ` + version + `, ` + packages,
		})
		if err != nil || len(got) != 1 || len(got[0].Packages) != 1 {
			t.Errorf("In of version %s = %+v, %v; want one package", version, got, err)
		}
	}

	for contents, want := range map[string]string{
		`{"lockfileVersion": 1, ` + packages: "version 1, and only [2 3]",
		`{"lockfileVersion": 4, ` + packages: "version 4, and only [2 3]",
		"{":                                  "read the lock",
	} {
		_, err := lock.In(t.Context(), tree.Files{"a/package-lock.json": contents})
		if err == nil || !strings.Contains(err.Error(), want) ||
			!strings.Contains(err.Error(), "a/package-lock.json") {
			t.Errorf("In of %q = %v, want an error naming the file and %q", contents, err, want)
		}
	}

	if _, err := lock.In(t.Context(), tree.Files{policy.File: "extends: []"}); err == nil {
		t.Error("In with an update policy that is none succeeded")
	}
}

// from is where a test's package is from.
type from string

// A package is read as from npm's own registry, as from elsewhere, or not at all.
const (
	npm       from = "npm's own registry"
	elsewhere from = "elsewhere"
	nowhere   from = "nowhere"
)

// where returns where source's one lock has its package real, or @scope/real, from.
func where(t *testing.T, source tree.Files) from {
	t.Helper()

	got, err := lock.In(t.Context(), source)
	if err != nil || len(got) != 1 {
		t.Fatalf("In = %+v, %v; want one lock", got, err)
	}

	is := func(p lock.Package) bool {
		if p.Version == "" {
			t.Errorf("%s has no version", p.Name)
		}

		return (p.Name == plain || p.Name == scoped) && p.Version == first
	}

	own, other := slices.ContainsFunc(got[0].Packages, is), slices.ContainsFunc(got[0].Elsewhere, is)

	switch {
	case own && !other:
		return npm
	case other && !own:
		return elsewhere
	case own:
		t.Error("the package is from both")
	}

	return nowhere
}

// A package is named as the lock's own fields do: an alias by its name, not its directory's.
// It is from npm's own registry when the lock resolves it there or doesn't say, and one
// bundled in another is from where that one is.
func TestIn_Entries(t *testing.T) {
	for name, tt := range map[string]struct {
		entries string
		want    from
	}{
		"npm's own": {
			`"node_modules/real": {"version": "1.0.0",
				"resolved": "https://registry.npmjs.org/real/-/real-1.0.0.tgz"}`, npm,
		},
		"npm's own, written otherwise": {
			`"node_modules/real": {"version": "1.0.0",
				"resolved": "HTTPS://Registry.npmjs.org:443/real/-/real-1.0.0.tgz"}`, npm,
		},
		"an alias": {
			`"node_modules/old": {"name": "@scope/real", "version": "1.0.0",
				"resolved": "https://registry.npmjs.org/@scope/real/-/real-1.0.0.tgz"}`, npm,
		},
		"one whose URL the lock omits": {
			`"node_modules/real": {"version": "1.0.0", "integrity": "sha512-x"}`, npm,
		},
		"another host's": {
			`"node_modules/real": {"version": "1.0.0",
				"resolved": "https://npm.example.com/real/-/real-1.0.0.tgz"}`, elsewhere,
		},
		"a host that starts as npm's own": {
			`"node_modules/real": {"version": "1.0.0",
				"resolved": "https://registry.npmjs.org.example.com/real-1.0.0.tgz"}`, elsewhere,
		},
		"npm's own host at another port": {
			`"node_modules/real": {"version": "1.0.0",
				"resolved": "https://registry.npmjs.org:8443/real-1.0.0.tgz"}`, elsewhere,
		},
		"npm's own name as the user of another host": {
			`"node_modules/real": {"version": "1.0.0",
				"resolved": "https://registry.npmjs.org@example.com/real-1.0.0.tgz"}`, elsewhere,
		},
		"bundled in npm's own": {
			`"node_modules/a": {"version": "2.0.0",
				"resolved": "https://registry.npmjs.org/a/-/a-2.0.0.tgz"},
			"node_modules/a/node_modules/real": {"version": "1.0.0", "inBundle": true}`, npm,
		},
		"bundled in another host's": {
			`"node_modules/a": {"version": "2.0.0", "resolved": "https://npm.example.com/a.tgz"},
			"node_modules/a/node_modules/real": {"version": "1.0.0", "inBundle": true}`, elsewhere,
		},
		"bundled two deep in another host's": {
			`"node_modules/a": {"version": "2.0.0", "resolved": "https://npm.example.com/a.tgz"},
			"node_modules/a/node_modules/b": {"version": "2.0.0", "inBundle": true},
			"node_modules/a/node_modules/b/node_modules/real": {
				"version": "1.0.0", "inBundle": true}`, elsewhere,
		},
		"bundled in a Git repository's": {
			`"node_modules/a": {"version": "2.0.0", "resolved": "git+ssh://git@example.com/a.git"},
			"node_modules/a/node_modules/real": {"version": "1.0.0", "inBundle": true}`, elsewhere,
		},
		"under another host's, but not bundled": {
			`"node_modules/a": {"version": "2.0.0", "resolved": "https://npm.example.com/a.tgz"},
			"node_modules/a/node_modules/real": {"version": "1.0.0"}`, npm,
		},
		"a file's": {
			`"node_modules/real": {"version": "1.0.0", "resolved": "file:real-1.0.0.tgz"}`, nowhere,
		},
		"a workspace's own": {`"packages/real": {"version": "1.0.0"}`, nowhere},
		"an absent optional peer": {
			`"node_modules/real": {"optional": true, "peer": true}`, nowhere,
		},
	} {
		if got := where(t, tree.Files{lock.File: lockOf(tt.entries)}); got != tt.want {
			t.Errorf("%s: from %s, want %s", name, got, tt.want)
		}
	}
}

// The registry that .npmrc sets, for a package's scope or for all, is where a package is from
// that the lock resolves from npm's own registry, or from nowhere it says. What only npm can
// tell, as a variable, is never npm's own.
func TestIn_Settings(t *testing.T) {
	const (
		own     = "https://registry.npmjs.org/real/-/real-1.0.0.tgz"
		other   = "https://npm.example.com/real/-/real-1.0.0.tgz"
		private = "registry=https://npm.example.com/\n"
		ofScope = "@scope:registry=https://npm.example.com/\n"
	)

	for name, tt := range map[string]struct {
		pkg, resolved, settings string
		want                    from
	}{
		"a token alone":              {plain, "", "//npm.example.com/:_authToken=${TOKEN}\n", npm},
		"npm's own set":              {plain, "", "registry=https://registry.npmjs.org/\n", npm},
		"another set":                {plain, "", private, elsewhere},
		"another set, npm's locked":  {plain, own, private, elsewhere},
		"set in quotes, with spaces": {plain, "", " registry = \"https://npm.example.com\"\n", elsewhere},
		"npm's own set in quotes":    {plain, "", "registry='https://registry.npmjs.org/'\n", npm},
		"the last line counts":       {plain, "", private + "registry=https://registry.npmjs.org/", npm},
		"commented out":              {plain, "", "; " + private + "# " + private, npm},
		"a variable":                 {plain, "", "registry=${NPM_REGISTRY}\n", elsewhere},
		"a variable of npm's own":    {plain, "", "registry=https://registry.npmjs.org/${X}", elsewhere},
		"its scope's":                {scoped, "", ofScope, elsewhere},
		"its scope's, npm's locked":  {scoped, own, ofScope, elsewhere},
		"another scope's":            {scoped, "", "@other:registry=https://npm.example.com/\n", npm},
		"its scope's in quotes": {
			scoped, "", "\"@scope:registry\"=https://npm.example.com/\n", elsewhere,
		},
		"its scope's in single quotes, npm's locked": {
			scoped, own, " '@scope:registry' = 'https://npm.example.com/'\n", elsewhere,
		},
		"its scope's with an escape in quotes": {
			scoped, "", `"\u0040scope:registry"=https://npm.example.com/`, elsewhere,
		},
		"its scope's with a comment in the key": {
			scoped, "", "@scope:registry ; ours = https://npm.example.com/\n", elsewhere,
		},
		"npm's own set for its scope, with a comment": {
			scoped, "", private + "@scope:registry=https://registry.npmjs.org # public\n", npm,
		},
		"a comment where the path would be": {
			plain, "", "registry=https://npm.example.com/;https://registry.npmjs.org/\n", elsewhere,
		},
		"an escaped semicolon": {
			plain, "", "registry=https://npm.example.com/a\\;b\n", elsewhere,
		},
		"a variable scope's": {
			scoped, "", "${SCOPE}:registry=https://npm.example.com/\n", elsewhere,
		},
		"a variable scope's, npm's locked": {
			scoped, own, "@${ORG}:registry=https://npm.example.com/\n", elsewhere,
		},
		"a variable scope's, and no scope": {
			plain, "", "${SCOPE}:registry=https://npm.example.com/\n", npm,
		},
		"a variable scope's, its own set": {
			scoped, "", "@scope:registry=https://registry.npmjs.org/\n" +
				"${SCOPE}:registry=https://npm.example.com/\n", npm,
		},
		"a variable scope's is npm's own": {
			scoped, "", "${SCOPE}:registry=https://registry.npmjs.org/\n", npm,
		},
		"in a section": {
			plain, "", private + "[other]\nregistry=https://registry.npmjs.org/\n", elsewhere,
		},
		"after a carriage return alone": {plain, "", "a=b\r" + private, elsewhere},
		"a scope's, and no scope":       {plain, "", ofScope, npm},
		"its scope is npm's own": {
			scoped, "", private + "@scope:registry=https://registry.npmjs.org/\n", npm,
		},
		"another host locked, npm's own set": {
			plain, other, "registry=https://registry.npmjs.org/\n", elsewhere,
		},
	} {
		entry := `"node_modules/` + tt.pkg + `": {"version": "1.0.0"`
		if tt.resolved != "" {
			entry += `, "resolved": "` + tt.resolved + `"`
		}

		got := where(t, tree.Files{lock.File: lockOf(entry + "}"), ".npmrc": tt.settings})
		if got != tt.want {
			t.Errorf("%s: from %s, want %s", name, got, tt.want)
		}
	}
}

// A mirror that the update policy names, a host or a path of whole elements under one, counts
// as npm's own registry, and what only starts like it doesn't.
func TestIn_Mirrors(t *testing.T) {
	for resolved, want := range map[string]from{
		"https://npm.example.com/npm-remote/real/-/real-1.0.0.tgz":           npm,
		"https://NPM.example.com:443/npm-remote/real/-/real-1.0.0.tgz":       npm,
		"https://npm.example.com/npm-remote-private/real/-/real.tgz":         elsewhere,
		"https://npm.example.com/npm-private/real/-/real-1.0.0.tgz":          elsewhere,
		"https://npm.example.com/npm-remote/../npm-private/real.tgz":         elsewhere,
		"https://npm.example.com/npm-remote/%2e%2e/npm-private/real.tgz":     elsewhere,
		"https://npm.example.com/real/-/real-1.0.0.tgz":                      elsewhere,
		"https://npm.example.com.example.org/npm-remote/real-1.0.0.tgz":      elsewhere,
		"https://mirror.example.org/real/-/real-1.0.0.tgz":                   npm,
		"https://mirror.example.org.example.com/real/-/real-1.0.0.tgz":       elsewhere,
		"https://mirror.example.org:8443/real/-/real-1.0.0.tgz":              elsewhere,
		"https://other.example.org/mirror.example.org/real/-/real-1.0.0.tgz": elsewhere,
	} {
		source := tree.Files{
			lock.File: lockOf(`"node_modules/real": {"version": "1.0.0", "resolved": "` + resolved + `"}`),
			policy.File: `registryAliases:
  npm.example.com/npm-remote: registry.npmjs.org
  mirror.example.org: registry.npmjs.org
`,
		}
		if got := where(t, source); got != want {
			t.Errorf("%s: from %s, want %s", resolved, got, want)
		}

		// The same place, as the registry that .npmrc sets.
		source[lock.File] = lockOf(`"node_modules/real": {"version": "1.0.0"}`)
		source[".npmrc"] = "registry=" + resolved

		if got := where(t, source); got != want {
			t.Errorf("%s in .npmrc: from %s, want %s", resolved, got, want)
		}
	}
}
