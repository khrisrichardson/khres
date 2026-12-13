// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/workspace"
)

func TestVerdict(t *testing.T) {
	const lib = "example.com/lib"

	v := &verdict{shared: map[string]bool{lib: true}, candidates: map[string]finding{}}
	reached := finding{pkg: lib + "/ws", name: "Reached", pos: "lib/ws/a.go:1:1"}
	dead := finding{pkg: lib + "/ws", name: "Dead", pos: "lib/ws/a.go:2:1"}
	unloaded := finding{pkg: lib + "/other", name: "Unloaded", pos: "lib/other/b.go:1:1"}
	own := finding{pkg: "example.com/app", name: "Own", pos: "app/c.go:1:1"}

	v.addLibraries([]finding{reached, dead, unloaded, own})
	// A Dagger module loads lib/ws and reaches Reached, not Dead; it never loads
	// lib/other, so it says nothing about Unloaded.
	v.addModule([]finding{dead}, map[string]bool{lib + "/ws": true})

	err := v.err()
	if err == nil {
		t.Fatal("no findings reported")
	}

	for _, want := range []string{"Dead", "Unloaded", "Own"} {
		if !strings.Contains(err.Error(), "unreachable func: "+want) {
			t.Errorf("%v\nwant %s reported", err, want)
		}
	}

	if strings.Contains(err.Error(), "Reached") {
		t.Errorf("%v\nreports Reached, which a module reaches", err)
	}
}

// moduleA is the module path of the first library the tests build.
const moduleA = "m/a"

// Libraries that require one another share a group, through any chain of
// requirements; one that shares none is a group of its own.
func TestLibraryGroups(t *testing.T) {
	const mb = "m/b"

	libs := []workspace.GoModule{
		{Path: "a", Module: moduleA, Requires: []string{mb, "x/y"}},
		{Path: "b", Module: mb},
		{Path: "c", Module: "m/c", Requires: []string{mb}},
		{Path: "d", Module: "m/d", Requires: []string{"x/y"}},
	}
	got := libraryGroups(libs)

	names := make([][]string, 0, len(got))
	for _, g := range got {
		n := make([]string, 0, len(g))
		for _, l := range g {
			n = append(n, l.Path)
		}

		names = append(names, n)
	}

	want := [][]string{{"a", "b", "c"}, {"d"}}
	if !slices.EqualFunc(names, want, slices.Equal[[]string]) {
		t.Errorf("libraryGroups() = %v, want %v", names, want)
	}
}

// The go.work uses every library, at the newest Go version any declares.
func TestGoWork(t *testing.T) {
	got, err := goWork([]workspace.GoModule{
		{Path: "a/pkg", Module: moduleA, GoVersion: "1.26"},
		{Path: "b/pkg", Module: "m/b", GoVersion: "1.27.4"},
		{Path: "c/pkg", Module: "m/c"},
	})

	want := "go 1.27.4\n\nuse (\n\t./a/pkg\n\t./b/pkg\n\t./c/pkg\n)\n"
	if err != nil || got != want {
		t.Errorf("goWork() = %q, %v; want %q", got, err, want)
	}
}

// A filter matches the packages of its modules and no module that only
// shares a prefix.
func TestModuleFilter(t *testing.T) {
	filter := regexp.MustCompile(moduleFilter([]string{moduleA, "dagger/x"}))
	for pkg, want := range map[string]bool{
		moduleA: true, "m/a/sub": true, "dagger/x": true, "m/ab": false, "dagger/xy/z": false,
	} {
		if got := filter.MatchString(pkg); got != want {
			t.Errorf("%s matches %s: %v, want %v", filter, pkg, got, want)
		}
	}
}
