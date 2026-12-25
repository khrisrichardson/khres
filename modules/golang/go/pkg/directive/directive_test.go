// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package directive

import (
	"reflect"
	"strings"
	"testing"
)

// The libraries the tests' repository holds, the pinned toolchain, and the
// floor it gives; and the module that raises a library's floor, with its
// release and an older one.
const (
	library   = "lib"
	renamed   = "renamed"
	raised    = "raised"
	low       = "low"
	toolchain = "1.27.5"
	floor     = "1.26.0"
	dep       = "example.com/dep"
	old       = "example.com/old"
	depGo     = "1.27"
	newGo     = "1.27.0"
	oldGo     = "1.16"
)

// repository is a repository of nine modules: a command that requires three
// libraries by their paths and replaces them with their directories, a fourth
// library replaced under another path, and four modules nothing requires, at,
// below and above the pinned toolchain, and with no go directive.
var repository = map[string][]byte{
	"cmd": []byte("module example.com/cmd\n\ngo 1.27.5\n\n" +
		"require (\n\texample.com/lib v0.0.0\n\texample.com/old v0.0.0\n" +
		"\texample.com/raised v0.0.0\n\texample.com/low v0.0.0\n)\n\n" +
		"replace example.com/lib => ../lib\n\nreplace example.com/old => ../renamed\n\n" +
		"replace example.com/raised => ../raised\n\nreplace example.com/low => ../low\n"),
	low:      []byte("module example.com/low\n\ngo 1.25.0\n"),
	"behind": []byte("module example.com/behind\n\ngo 1.26.0\n"),
	"ahead":  []byte("module example.com/ahead\n\ngo 1.28.0\n"),
	"bare":   []byte("module example.com/bare\n"),
	library:  []byte("module example.com/lib\n\ngo 1.27.5\n"),
	renamed:  []byte("module example.com/renamed\n\ngo 1.26.0\n"),
	raised:   []byte("module example.com/raised\n\ngo 1.27.0\n"),
	"app":    []byte("module example.com/app\n\ngo 1.27.5\n"),
}

// graphs are the requirements of the repository's libraries: lib's raise its
// floor above the oldest supported release, but not to its own directive;
// renamed's need an older Go than the oldest supported release; and raised's
// need the release it names.
var graphs = map[string][]Requirement{
	library: {{Path: old, Go: oldGo}, {Path: dep, Go: depGo}},
	renamed: {{Path: old, Go: oldGo}},
	raised:  {{Path: "example.com/new", Go: newGo}, {Path: dep, Go: depGo}},
	low:     {{Path: old, Go: oldGo}},
}

func TestFloor(t *testing.T) {
	t.Parallel()

	for version, want := range map[string]string{
		toolchain: floor, "go" + toolchain: floor, "1.28.0": newGo, "1.27rc1": floor,
	} {
		if got, err := Floor(version); err != nil || got != want {
			t.Errorf("Floor(%q) = %q, %v; want %q", version, got, err, want)
		}
	}

	for _, bad := range []string{"", "x", "1.0.1", "1.28rc"} {
		if _, err := Floor(bad); err == nil {
			t.Errorf("Floor(%q) = nil error, want one", bad)
		}
	}
}

func TestLibraries(t *testing.T) {
	t.Parallel()

	got, err := Libraries(repository)
	if want := []string{library, low, raised, renamed}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Libraries() = %v, %v; want %v", got, err, want)
	}
}

func TestGraph(t *testing.T) {
	t.Parallel()

	got := Graph("example.com/a 1.27.0\n\nexample.com/b\nexample.com/c 1.16\n")
	want := []Requirement{{Path: "example.com/a", Go: newGo}, {Path: "example.com/c", Go: oldGo}}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("Graph() = %v; want %v", got, want)
	}
}

// A library above the floor its graph sets fails, naming the module that sets
// it, and one below the oldest supported release fails, naming that release;
// one at the oldest supported release and one at the floor its graph sets pass.
// A module nothing requires fails below or above the pinned toolchain, or with
// no go directive, and passes at it.
func TestCheck(t *testing.T) {
	t.Parallel()

	got, err := Check(repository, toolchain, graphs)
	want := []Violation{
		{Dir: library, Directive: toolchain, Want: depGo, Library: true, SetBy: dep},
		{Dir: low, Directive: "1.25.0", Want: floor, Library: true},
		{Dir: "ahead", Directive: "1.28.0", Want: toolchain},
		{Dir: "bare", Want: toolchain},
		{Dir: "behind", Directive: floor, Want: toolchain},
	}

	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("Check() = %v, %v; want %v", got, err, want)
	}

	const pinnedToolchain = "go 1.27.5, the pinned toolchain"

	for i, parts := range [][]string{
		{"lib: go 1.27.5", "go 1.27, the go directive of example.com/dep"},
		{"low: go 1.25.0", "go 1.26.0, the oldest supported release"},
		{"ahead: go 1.28.0", pinnedToolchain},
		{"bare: no go directive, which Go reads as go 1.16", pinnedToolchain},
		{"behind: go 1.26.0", pinnedToolchain},
	} {
		s := got[i].String()
		if !strings.Contains(s, parts[0]) || !strings.Contains(s, parts[1]) {
			t.Errorf("String() = %q; want %q and %q", s, parts[0], parts[1])
		}

		if r := got[i].Reason(); strings.HasPrefix(r, got[i].Dir+":") || !strings.HasSuffix(s, r) {
			t.Errorf("Reason() = %q; want String() %q without its directory", r, s)
		}
	}
}

// With no graph, a library's floor is the oldest supported release, and the
// toolchain may be named as go env GOVERSION prints it.
func TestCheckSupported(t *testing.T) {
	t.Parallel()

	got, err := Check(repository, "go"+toolchain, nil)
	if err != nil || len(got) != 6 {
		t.Fatalf("Check() = %v, %v; want lib, low, raised, ahead, bare and behind", got, err)
	}

	if got[0].Want != floor || got[0].SetBy != "" || got[2].Dir != raised {
		t.Errorf("Check() = %v; want lib and raised held to %q", got, floor)
	}
}

func TestCheckErrors(t *testing.T) {
	t.Parallel()

	if _, err := Check(repository, "x", graphs); err == nil {
		t.Error("Check() with a bad toolchain = nil error, want one")
	}

	for name, mods := range map[string]map[string][]byte{
		"malformed": {"m": []byte("module\n")},
		"nameless":  {"m": []byte("go 1.27.5\n")},
	} {
		if _, err := Check(mods, toolchain, graphs); err == nil {
			t.Errorf("Check(%s) = nil error, want one", name)
		}
	}
}
