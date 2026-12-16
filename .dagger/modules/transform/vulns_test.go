// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"maps"
	"slices"
	"testing"

	"golang.org/x/mod/module"

	"github.com/khrisrichardson/khres/modules/google/osv.dev/pkg/osv"
)

// TestMovable checks that a fix may move every requirement, direct or
// indirect, but one go.mod replaces and the Dagger SDK.
func TestMovable(t *testing.T) {
	got, err := movable("go.mod", []byte(`module dagger/x

go 1.27.4

require (
	dagger.io/dagger v0.20.0
	github.com/khrisrichardson/khres/modules/dagger/dagger/pkg v0.0.0-00010101000000-000000000000
	golang.org/x/mod v0.43.0
)

require golang.org/x/net v0.61.0 // indirect

replace github.com/khrisrichardson/khres/modules/dagger/dagger/pkg => ../pkg
`))
	if err != nil {
		t.Fatal(err)
	}

	want := []osv.Package{
		{Ecosystem: osv.Go, Name: "golang.org/x/mod", Version: "v0.43.0"},
		{Ecosystem: osv.Go, Name: "golang.org/x/net", Version: "v0.61.0"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("movable = %v, want %v", got, want)
	}
}

// TestFirstRelease checks that an untagged fix moves to the smallest tagged
// release at or above it, never a prerelease, and to none while there is none.
func TestFirstRelease(t *testing.T) {
	const (
		fix    = "v0.58.1-0.20261009181718-2f1f834330b2"
		before = "v0.58.0"
		first  = "v0.59.0"
	)
	for _, c := range []struct {
		versions []string
		want     string
	}{
		{[]string{"v0.57.0", before, "v0.60.0", first}, first},
		{[]string{before, first + "-rc.1", first}, first},
		{[]string{"v0.57.0", before}, ""},
		{nil, ""},
	} {
		if got := firstRelease(c.versions, fix); got != c.want {
			t.Errorf("firstRelease(%v) = %q, want %q", c.versions, got, c.want)
		}
	}
}

// TestRequiresBelow checks that a fix moves a requirement only while go.mod
// requires it below the fix: once another fix's release has raised it, as
// golang.org/x/net v0.64.0 raises golang.org/x/crypto to v0.60.0, its own
// smaller fix would move it back down, and so would move x/net down too.
func TestRequiresBelow(t *testing.T) {
	gomod := func(crypto string) []byte {
		return []byte("module x\n\ngo 1.27.4\n\nrequire (\n" +
			"\tgolang.org/x/crypto " + crypto + "\n\tgolang.org/x/net v0.64.0\n)\n")
	}

	crypto := module.Version{Path: "golang.org/x/crypto", Version: "v0.59.0"}
	for _, c := range []struct {
		contents []byte
		fix      module.Version
		want     bool
	}{
		{gomod("v0.50.0"), crypto, true},
		{gomod("v0.59.0"), crypto, false},
		{gomod("v0.60.0"), crypto, false},
		{gomod("v0.50.0"), module.Version{Path: "golang.org/x/mod", Version: "v0.43.0"}, false},
	} {
		got, err := requiresBelow("go.mod", c.contents, c.fix)
		if err != nil || got != c.want {
			t.Errorf("requiresBelow(%s) with\n%s= %v, %v; want %v", c.fix, c.contents, got, err, c.want)
		}
	}
}

// TestHolds checks that a replace with a version holds its requirement at that
// version, and a replace by a directory holds none.
func TestHolds(t *testing.T) {
	got, err := holds("go.mod", []byte(`module dagger/x

go 1.27.4

require (
	github.com/khrisrichardson/khres/modules/dagger/dagger/pkg v0.0.0-00010101000000-000000000000
	github.com/sigstore/sigstore v1.11.4
)

replace (
	github.com/khrisrichardson/khres/modules/dagger/dagger/pkg => ../pkg
	github.com/sigstore/sigstore => github.com/sigstore/sigstore v1.10.9
)
`))
	if err != nil {
		t.Fatal(err)
	}

	want := map[string]string{"github.com/sigstore/sigstore": "v1.10.9"}
	if !maps.Equal(got, want) {
		t.Errorf("holds = %v, want %v", got, want)
	}
}

// TestOutgrows checks that a release outgrows a hold when its go.mod requires
// the held module above the held version, as go-tuf v2.6.0 requires
// sigstore/sigstore v1.11.3 where cosign holds v1.10.9, and only then.
func TestOutgrows(t *testing.T) {
	const release = `module github.com/theupdateframework/go-tuf/v2

go 1.24.0

require (
	github.com/sigstore/sigstore v1.11.3
	golang.org/x/crypto v0.60.0
)
`

	held := "github.com/sigstore/sigstore"

	for _, c := range []struct {
		hold, want string
	}{
		{"v1.10.9", held},
		{"v1.11.3", ""},
		{"v1.11.4", ""},
	} {
		got, err := outgrows("go.mod", []byte(release), map[string]string{held: c.hold})
		if err != nil {
			t.Fatal(err)
		}

		if got != c.want {
			t.Errorf("outgrows with %s held at %s = %q, want %q", held, c.hold, got, c.want)
		}
	}

	got, err := outgrows("go.mod", []byte(release), map[string]string{})
	if err != nil {
		t.Fatal(err)
	}

	if got != "" {
		t.Errorf("outgrows with nothing held = %q, want \"\"", got)
	}
}
