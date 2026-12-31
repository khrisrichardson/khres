// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package pins

import (
	"maps"
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
	"github.com/khrisrichardson/khres/modules/kptdev/krm-functions-catalog/pkg/krmignore"
)

// line is a line of a YAML file that names a setter.
const line = "A: b # kpt-set: ${c}\n"

// pinned is a YAML file with a pin, and krmignoreContents the .krmignore,
// which leaves out the directory ignored.
const (
	pinned            = "m/env.yaml"
	krmignoreContents = "ignored\n"
)

// pinnedTree is a workspace with a pinned file, a YAML file with no pin, and a
// pin in a directory the .krmignore leaves out.
var pinnedTree = tree.Files{
	pinned:           "name: env\n" + line,
	"m/other.yaml":   "name: other\n",
	"ignored/x.yaml": line,
	krmignore.File:   krmignoreContents,
}

// Files is registered, with what a reader holds of each file it finds.
func TestFilesRegistered(t *testing.T) {
	if err := discovery.Unregistered([]string{Files}); err != nil {
		t.Fatal(err)
	}

	i := slices.IndexFunc(discovery.Registered(), func(d discovery.Discovery) bool {
		return d.StandsIn == Files
	})
	if i < 0 || discovery.Registered()[i].Holds == nil {
		t.Fatalf("%s is not registered held by part", Files)
	}
}

// Files finds the .krmignore and each pinned file it does not ignore.
func TestFilesDiscovered(t *testing.T) {
	got, err := discovery.Discover(t.Context(), pinnedTree, []string{Files})
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{krmignore.File, pinned}; !slices.Equal(got[Files], want) {
		t.Errorf("Discover = %q, want %q", got[Files], want)
	}
}

// A reader of Files holds the .krmignore whole and of each pinned file its
// pins alone.
func TestFilesHeld(t *testing.T) {
	got, err := discovery.Held(t.Context(), pinnedTree, []string{Files})
	if err != nil {
		t.Fatal(err)
	}

	want := map[string]string{krmignore.File: krmignoreContents, pinned: line}
	if !maps.Equal(got[Files], want) {
		t.Errorf("Held = %q, want %q", got[Files], want)
	}
}

// Read reads the pins of each YAML file the .krmignore does not ignore.
func TestRead(t *testing.T) {
	got, err := Read(t.Context(), pinnedTree)
	if err != nil {
		t.Fatal(err)
	}

	if len(got) != 1 || got[0].File != pinned || got[0].Setter != "c" || got[0].Pinned() != "b" {
		t.Errorf("Read = %+v, want the pin of %s alone", got, pinned)
	}
}

// Transformers is registered.
func TestTransformersRegistered(t *testing.T) {
	if err := discovery.Unregistered([]string{Transformers}); err != nil {
		t.Fatal(err)
	}
}

// MarkedFiles finds the .krmignore, the update policy and each YAML and Go file that marks a pin or
// names a setter, but those it ignores and Go's tests, and a reader holds each
// whole.
func TestMarkedFilesDiscovered(t *testing.T) {
	const mark = "package a\n\nconst g = \"1\" // pin: pkg:apk/wolfi/git\n"

	source := tree.Files{
		pinned: "name: env\n" + line, "m/other.yaml": "name: other\n", markedGo: mark,
		"m/b.go": "package a\n", testGo: mark, "ignored/a.go": mark,
		krmignore.File: krmignoreContents,
	}

	got, err := discovery.Discover(t.Context(), source, []string{MarkedFiles})
	if err != nil {
		t.Fatal(err)
	}

	want := []string{krmignore.File, markedGo, pinned, policy.File}
	if !slices.Equal(got[MarkedFiles], want) {
		t.Errorf("Discover = %q, want %q", got[MarkedFiles], want)
	}
}
