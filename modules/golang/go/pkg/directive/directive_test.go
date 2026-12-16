// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package directive

import (
	"reflect"
	"strings"
	"testing"
)

// The library the tests' repository holds, the pinned toolchain, and the floor
// it gives.
const (
	library   = "lib"
	toolchain = "1.27.5"
	floor     = "1.26.0"
)

// repository is a repository of four modules: a command that requires one
// library by its path and replaces it with its directory, a second library
// replaced under another path, and a module nothing requires.
var repository = map[string][]byte{
	"cmd": []byte("module example.com/cmd\n\ngo 1.27.5\n\n" +
		"require (\n\texample.com/lib v0.0.0\n\texample.com/old v0.0.0\n)\n\n" +
		"replace example.com/lib => ../lib\n\nreplace example.com/old => ../renamed\n"),
	library:   []byte("module example.com/lib\n\ngo 1.27.5\n"),
	"renamed": []byte("module example.com/renamed\n\ngo 1.26.0\n"),
	"app":     []byte("module example.com/app\n\ngo 1.27.5\n"),
}

func TestFloor(t *testing.T) {
	t.Parallel()

	for version, want := range map[string]string{
		toolchain: floor, "1.28.0": "1.27.0", "1.27rc1": floor,
	} {
		if got, err := Floor(version); err != nil || got != want {
			t.Errorf("Floor(%q) = %q, %v; want %q", version, got, err, want)
		}
	}

	for _, bad := range []string{"", "x", "1.0.1"} {
		if _, err := Floor(bad); err == nil {
			t.Errorf("Floor(%q) = nil error, want one", bad)
		}
	}
}

func TestLibraries(t *testing.T) {
	t.Parallel()

	got, err := Libraries(repository)
	if want := []string{library, "renamed"}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Libraries() = %v, %v; want %v", got, err, want)
	}
}

// A library at the pinned toolchain's release fails; one at the oldest
// supported release, and a module nothing requires, pass.
func TestCheck(t *testing.T) {
	t.Parallel()

	got, err := Check(repository, toolchain)
	want := []Violation{{Dir: library, Directive: toolchain, Floor: floor}}

	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("Check() = %v, %v; want %v", got, err, want)
	}

	s := got[0].String()
	if !strings.Contains(s, "lib: go 1.27.5") || !strings.Contains(s, "go 1.26.0") {
		t.Errorf("String() = %q", s)
	}
}

func TestCheckErrors(t *testing.T) {
	t.Parallel()

	if _, err := Check(repository, "x"); err == nil {
		t.Error("Check() with a bad toolchain = nil error, want one")
	}

	for name, mods := range map[string]map[string][]byte{
		"malformed": {"m": []byte("module\n")},
		"nameless":  {"m": []byte("go 1.27.5\n")},
	} {
		if _, err := Check(mods, toolchain); err == nil {
			t.Errorf("Check(%s) = nil error, want one", name)
		}
	}
}
