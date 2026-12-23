// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	pinsapply "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/apply"
)

// The names of the Wolfi packages wolfiPins pins.
const git, libstdc = "git", "libstdc++"

// wolfiPins is a tree that pins two Wolfi packages, one of them twice, and one
// package of npm.
var wolfiPins = tree.Files{
	"a.yaml": "a: 1-r0 # pin: pkg:apk/wolfi/libstdc++\nb: 2-r0 # pin: pkg:apk/wolfi/git\n" +
		"c: 3.0.0 # pin: pkg:npm/prettier\n",
	"b.yaml": "a: 2-r0 # pin: pkg:apk/wolfi/git\n",
}

// Wolfi is asked once, of every package the workspace pins, by its own name.
func TestWolfiVersion(t *testing.T) {
	asked := 0
	read := wolfiVersion(wolfiPins, func(_ context.Context, names []string) ([]string, error) {
		asked++

		if want := []string{git, libstdc}; !slices.Equal(names, want) {
			t.Errorf("Wolfi was asked for %v, want %v", names, want)
		}

		return []string{"git=2-r1", "libstdc++=1-r1"}, nil
	})

	for _, tt := range []struct {
		name, version string
		has           bool
	}{{git, "2-r1", true}, {libstdc, "1-r1", true}, {git, "1-r1", false}} {
		got, err := read(t.Context(), tt.name, tt.version)
		if err != nil || got.Withdrawn != "" || (got.Missing == "") != tt.has {
			t.Errorf("%s %s = %+v, %v; want it listed: %v", tt.name, tt.version, got, err, tt.has)
		}
	}

	if asked != 1 {
		t.Errorf("Wolfi was asked %d times, want once", asked)
	}
}

// An index that could not be read says nothing of any package.
func TestWolfiVersionFails(t *testing.T) {
	down := errors.New("no key verifies the index")
	read := wolfiVersion(wolfiPins, func(context.Context, []string) ([]string, error) {
		return nil, down
	})

	for _, name := range []string{git, libstdc} {
		if got, err := read(t.Context(), name, "2-r1"); !errors.Is(err, down) {
			t.Errorf("%s = %+v, %v; want the index's error", name, got, err)
		}
	}
}

// Every kind of version alone that the workspace pins has a reader.
func TestVersionsRegistered(t *testing.T) {
	registered := pinsapply.RegisteredVersions()
	for _, kind := range []string{"pkg:npm/", "pkg:cargo/"} {
		if registered[kind] == nil {
			t.Errorf("no package registers what reads the versions of %s", kind)
		}
	}
}
