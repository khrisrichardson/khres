// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

// raceContext and plainContext are what go list prints of the builds the checks run, and
// windowsContext and taggedContext of two that a repository may declare.
const (
	raceContext    = "linux\namd64\ngc\ntrue\n\ngoexperiment.jsonv2 amd64.v1 race\ngo1.1 go1.27\n"
	plainContext   = "linux\namd64\ngc\nfalse\n\ngoexperiment.jsonv2 amd64.v1\ngo1.1 go1.27\n"
	windowsContext = "windows\namd64\ngc\nfalse\n\namd64.v1\ngo1.1 go1.27\n"
	taggedContext  = "linux\namd64\ngc\nfalse\nintegration\namd64.v1\ngo1.1 go1.27\n"
)

// The file the constraint tests plant.
const planted = "a/x.go"

// A file is a finding when neither build includes it, by its constraint or its name, and
// the tag ignore would not.
func TestLeftOut(t *testing.T) {
	const (
		left = "no build the checks run includes this file: "
		fix  = "; declare a build that does in go-validate's setting builds, or remove the constraint"
		name = left + "its name is for another platform" + fix
		rest = "\n\npackage x\n"
	)

	builds := contextsOf(t, raceContext, plainContext)

	for contents, want := range map[string][]finding{
		"//go:build integration" + rest: {
			{file: planted, line: 1, message: left + "//go:build integration" + fix},
		},
		"// A comment.\n\n//go:build linux && arm64" + rest: {
			{file: planted, line: 3, message: left + "//go:build linux && arm64" + fix},
		},
		"// +build windows\n// +build amd64" + rest: {
			{file: planted, line: 1, message: left + "// +build windows" + fix},
		},
		"// +build windows" + rest + "\n//go:build linux\n": {
			{file: planted, line: 1, message: left + "// +build windows" + fix},
		},
		"// +build linux\n//go:build windows" + rest: {
			{file: planted, line: 2, message: left + "//go:build windows" + fix},
		},
		"//go:build go1.28" + rest: {
			{file: planted, line: 1, message: left + "//go:build go1.28" + fix},
		},
		"//go:build !race && cgo" + rest: {
			{file: planted, line: 1, message: left + "//go:build !race && cgo" + fix},
		},
		"//go:build race" + rest:                             nil,
		"//go:build !race" + rest:                            nil,
		"//go:build cgo" + rest:                              nil,
		"//go:build !cgo" + rest:                             nil,
		"//go:build unix && !windows && gc && go1.27" + rest: nil,
		"//go:build ignore" + rest:                           nil,
		"package x\n\n// The line below is no constraint.\n//go:build integration\n": nil,
		"": nil,
	} {
		got, _, err := leftOut([]string{planted}, map[string]string{planted: contents}, builds, nil)
		if err != nil {
			t.Errorf("%q: %v", contents, err)
		}

		if !slices.Equal(got, want) {
			t.Errorf("%q: leftOut = %+v, want %+v", contents, got, want)
		}
	}

	files := []string{
		"a/x_windows.go", "a/x_linux_arm64_test.go", "a/x_linux.go", "a/x_test.go", "a/windows.go",
	}
	want := []finding{{file: files[0], message: name}, {file: files[1], message: name}}

	got, _, err := leftOut(files, nil, builds, nil)
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("leftOut(%v) = %+v, %v, want %+v", files, got, err, want)
	}

	_, _, err = leftOut(
		[]string{planted}, map[string]string{planted: "//go:build a b" + rest}, builds, nil,
	)
	if err == nil || !strings.Contains(err.Error(), planted) {
		t.Errorf("a constraint go/build cannot read: %v, want an error that names the file", err)
	}
}

// A file a declared build includes is no finding, and is that build's, as it is of each
// that includes it. A build with no file that the checks leave out includes none.
func TestLeftOutDeclared(t *testing.T) {
	const windows, tagged, ignored = "a/x_windows.go", "b/x.go", "b/ignored.go"

	contents := map[string]string{
		tagged:  "//go:build integration\n\npackage b\n",
		ignored: "//go:build integration && ignore\n\npackage b\n",
	}
	files := []string{planted, windows, ignored, tagged}
	declared := contextsOf(t, windowsContext, taggedContext, plainContext, windowsContext)

	unbuilt, only, err := leftOut(files, contents, contextsOf(t, raceContext, plainContext), declared)
	if err != nil || len(unbuilt) > 0 {
		t.Errorf("leftOut = %+v, %v, want no finding", unbuilt, err)
	}

	want := []onlyIn{
		{files: []string{windows}, included: true},
		{files: []string{tagged}, included: true},
		{},
		{files: []string{windows}, included: true},
	}
	if !reflect.DeepEqual(only, want) {
		t.Errorf("leftOut's builds = %+v, want %+v", only, want)
	}

	// A build that would include only a file meant for none is not in vain.
	_, only, err = leftOut([]string{ignored}, contents, contextsOf(t, plainContext), declared[1:2])
	if want := []onlyIn{{included: true}}; err != nil || !reflect.DeepEqual(only, want) {
		t.Errorf("leftOut's builds = %+v, %v, want %+v", only, err, want)
	}
}

// The files the go command ignores are those of testdata and vendor directories, those
// named with a _ or a dot, or below such a directory of their module, those its go.mod
// ignores, and those in no module.
func TestIgnored(t *testing.T) {
	ignores, err := ignoredDirs(map[string]string{
		".hidden/m":    "module example.com/hidden\n",
		"m":            "module example.com/m\n\nignore (\n\t./top\n\tany/where\n)\n",
		"m/nested":     "module example.com/m/nested\n",
		"m/testdata/n": "module example.com/n\n",
		"m/vendor/n":   "module example.com/n\n",
	})
	if err != nil {
		t.Fatal(err)
	}

	for file, want := range map[string]bool{
		"m/x.go": false, "m/a/x.go": false, ".hidden/m/a/x.go": false, "m/nested/top/x.go": false,
		"m/a/top/x.go": false, "m/topmost/x.go": false, "m/any/x.go": false, "m/vendored/x.go": false,
		"m/top/x.go": true, "m/top/a/x.go": true, "m/any/where/x.go": true,
		"m/a/any/where/b/x.go": true,
		"m/testdata/x.go":      true, "m/testdata/n/x.go": true, "m/vendor/n/x.go": true,
		"m/a/vendor/b/x.go": true,
		"m/_x.go":           true, "m/.x.go": true, "m/_a/x.go": true, "m/.a/b/x.go": true,
		"x.go": true, "other/x.go": true,
	} {
		if got := ignores.ignored(file); got != want {
			t.Errorf("ignored(%s) = %v, want %v", file, got, want)
		}
	}

	_, err = ignoredDirs(map[string]string{"m": "ignore\n"})
	if err == nil || !strings.Contains(err.Error(), "m/go.mod") {
		t.Errorf("ignoredDirs of a broken go.mod: %v, want an error that names it", err)
	}
}
