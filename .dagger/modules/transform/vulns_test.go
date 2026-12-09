// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/toolchains/google/osv.dev/pkg/osv"
)

// TestMovable checks that a fix may move every requirement, direct or
// indirect, but one go.mod replaces and the Dagger SDK.
func TestMovable(t *testing.T) {
	got, err := movable("go.mod", []byte(`module dagger/x

go 1.27.4

require (
	dagger.io/dagger v0.20.0
	github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg v0.0.0-00010101000000-000000000000
	golang.org/x/mod v0.43.0
)

require golang.org/x/net v0.61.0 // indirect

replace github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg => ../pkg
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
