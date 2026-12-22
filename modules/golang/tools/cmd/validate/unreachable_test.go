// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"regexp"
	"slices"
	"testing"

	gomodule "github.com/khrisrichardson/khres/modules/golang/go/pkg/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
)

// deadName and deadFile name the unreachable function the tests plant.
const (
	deadName = "Dead"
	deadFile = "a/x.go"
)

func TestVerdict(t *testing.T) {
	const lib = "example.com/lib"

	v := &verdict{shared: map[string]bool{lib: true}, candidates: map[string]finding{}}
	reached := finding{pkg: lib + "/ws", name: "Reached", file: "lib/ws/a.go", line: 1, column: 1}
	dead := finding{pkg: lib + "/ws", name: deadName, file: "lib/ws/a.go", line: 2, column: 1}
	unloaded := finding{
		pkg: lib + "/other", name: "Unloaded", file: "lib/other/b.go", line: 1, column: 1,
	}
	own := finding{pkg: "example.com/app", name: "Own", file: "app/c.go", line: 1, column: 1}

	v.addLibraries([]finding{reached, dead, unloaded, own})
	// A Dagger module loads lib/ws and reaches Reached, not Dead; it never loads
	// lib/other, so it says nothing about Unloaded.
	v.addModule([]finding{dead}, map[string]bool{lib + "/ws": true})

	found := v.findings()

	names := make([]string, 0, len(found))
	for _, f := range found {
		names = append(names, f.name)
	}

	// By file, then line: app/c.go, lib/other/b.go, lib/ws/a.go.
	if want := []string{"Own", "Unloaded", deadName}; !slices.Equal(names, want) {
		t.Errorf("findings = %v, want %v", names, want)
	}
}

// The modules are what deadcode examined; each function it reports is a
// finding at its file, line and column; no module examined nothing.
func TestJudge(t *testing.T) {
	dead := finding{pkg: moduleA, name: deadName, file: deadFile, line: 4, column: 6}

	for _, c := range []struct {
		name     string
		examined []string
		found    []finding
		want     outcome.Outcome
	}{
		{"clean", []string{"a"}, nil, outcome.Clean},
		{"a dead function", []string{"a"}, []finding{dead}, outcome.Findings},
		{"no module", nil, nil, outcome.CouldNotRun},
	} {
		t.Run(c.name, func(t *testing.T) {
			run := outcome.NewRun("deadcode", "0.42.0")
			judge(run, c.examined, c.found)

			if got := outcome.Of(run); got != c.want {
				t.Errorf("outcome = %v, want %v", got, c.want)
			}

			if len(c.found) == 0 {
				return
			}

			region := run.Results[0].Locations[0].PhysicalLocation.Region
			if *region.StartLine != 4 || *region.StartColumn != 6 {
				t.Errorf("region = %d:%d, want 4:6", *region.StartLine, *region.StartColumn)
			}
		})
	}
}

// moduleA is the module path of the first library the tests build.
const moduleA = "m/a"

// Libraries that require one another share a group, through any chain of
// requirements; one that shares none is a group of its own.
func TestLibraryGroups(t *testing.T) {
	const mb = "m/b"

	libs := []gomodule.GoModule{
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
	got, err := goWork([]gomodule.GoModule{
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

// Findings in one file come in line order, whatever order the runs found them.
func TestVerdictOrdersLines(t *testing.T) {
	v := &verdict{shared: map[string]bool{}, candidates: map[string]finding{}}
	v.addLibraries([]finding{
		{pkg: moduleA, name: "Later", file: deadFile, line: 9, column: 1},
		{pkg: moduleA, name: "Earlier", file: deadFile, line: 2, column: 1},
	})

	if found := v.findings(); found[0].name != "Earlier" {
		t.Errorf("first finding = %s, want Earlier", found[0].name)
	}
}

// A file deadcode gives relative to the module it runs in, or absolute under
// the mount, is relative to the workspace root.
func TestWorkspaceFile(t *testing.T) {
	m := gomodule.GoModule{Path: "a"}
	for file, want := range map[string]string{"x.go": deadFile, mount + "/b/y.go": "b/y.go"} {
		if got := workspaceFile(m, file); got != want {
			t.Errorf("workspaceFile(%q) = %q, want %q", file, got, want)
		}
	}
}
