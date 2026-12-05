// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"testing"
)

func TestLibraryFuncs(t *testing.T) {
	const src = `package workspace

// Sources returns the workspace's files: everything but .git. It reads them lazily.
func Sources(ws *core.Workspace) *core.Directory { return nil }

// SetterValues reads values, e.g. a tag.
func SetterValues(template, value string) (map[string]string, bool) { return nil, false }

// unexported is left out.
func unexported() {}

// Method is left out.
func (p *Pin) Method() {}
`
	got, err := libraryFuncs("pkg/workspace/workspace.go", src)
	if err != nil {
		t.Fatal(err)
	}
	want := []libraryFunc{
		{
			name: "Sources", call: "Sources(ws)", file: "pkg/workspace/workspace.go", line: 4,
			summary: "Returns the workspace's files: everything but .git",
		},
		{
			name: "SetterValues", call: "SetterValues(template, value)",
			file: "pkg/workspace/workspace.go", line: 7,
			summary: "Reads values, e.g. a tag",
		},
	}
	if !slices.Equal(got, want) {
		t.Errorf("libraryFuncs = %+v\nwant %+v", got, want)
	}

	const undocumented = "package p\n\n// does things.\nfunc Undocumented() {}\n"
	if _, err := libraryFuncs("p.go", undocumented); err == nil {
		t.Error("libraryFuncs accepted a doc comment that does not begin with the name")
	}
}

// A sentence ends at a period and a space, or at the end, but not after an
// abbreviation or inside a file name.
func TestFirstSentence(t *testing.T) {
	for in, want := range map[string]string{
		"Reads values, e.g. a tag. More.":       "Reads values, e.g. a tag",
		"A module for conform. dagger wrote it": "A module for conform",
		"Reads env.yaml and go.mod.":            "Reads env.yaml and go.mod",
		"No period":                             "No period",
		"Lists them (i.e. all). Then more.":     "Lists them (i.e. all)",
	} {
		if got := firstSentence(in); got != want {
			t.Errorf("firstSentence(%q) = %q, want %q", in, got, want)
		}
	}
}
