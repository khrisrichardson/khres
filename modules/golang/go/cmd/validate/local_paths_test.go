// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"strings"
	"testing"
)

// The go.mod and go.work files the path tests read, by their paths in the repository.
const (
	goWork     = "go.work"
	nestedMod  = "a/go.mod"
	deeperMod  = "a/b/go.mod"
	nestedWork = "a/go.work"
)

// A path in a directive is a finding, at its line, when it leads out of the repository
// from the directory of its file, or is absolute, and not otherwise.
func TestOutsidePaths(t *testing.T) {
	const (
		mod  = "module example.com/m\n\ngo 1.27\n\n"
		work = "go 1.27\n\n"
		rest = ", which is outside the repository, so no one else can build this commit"
	)

	for name, c := range map[string]struct {
		file, contents string
		want           []finding
	}{
		"a sibling checkout": {goMod, mod + "replace example.com/a => ../a\n", []finding{
			{file: goMod, line: 5, message: "replace example.com/a names ../a" + rest},
		}},
		"the directory above": {goMod, mod + "replace example.com/a => ..\n", []finding{
			{file: goMod, line: 5, message: "replace example.com/a names .." + rest},
		}},
		"out by way of a directory": {goMod, mod + "replace example.com/a => ./a/../../b\n", []finding{
			{file: goMod, line: 5, message: "replace example.com/a names ./a/../../b" + rest},
		}},
		"one of a block, held at a version": {
			deeperMod,
			mod + "replace (\n\texample.com/a v1.0.0 => ../../a\n\texample.com/b v1.0.0 => ../../../b\n)\n",
			[]finding{{
				file: deeperMod, line: 7, message: "replace example.com/b names ../../../b" + rest,
			}},
		},
		"an absolute path": {nestedMod, mod + "replace example.com/a => /src/a\n", []finding{
			{file: nestedMod, line: 5, message: "replace example.com/a names /src/a" + rest},
		}},
		"an absolute path on Windows": {
			nestedMod, mod + "replace example.com/a => C:/src/a\n",
			[]finding{{
				file: nestedMod, line: 5, message: "replace example.com/a names C:/src/a" + rest,
			}},
		},
		"directories of the repository": {
			deeperMod, mod + "replace example.com/a => ../..\n\nreplace example.com/b => ./..b\n", nil,
		},
		"a directory whose name starts with two dots": {
			goMod, mod + "replace example.com/a => ./..a\n", nil,
		},
		"another module": {
			goMod, mod + "replace example.com/a => example.com/b v1.0.0\n",
			nil,
		},
		"a workspace of the repository": {goWork, work + "use .\n\nuse ./a\n", nil},
		"a workspace that reaches out": {
			nestedWork,
			work + "use (\n\t.\n\t..\n\t../..\n\t/src/b\n)\n\nreplace example.com/c => ../../c\n",
			[]finding{
				{file: nestedWork, line: 6, message: "use names ../.." + rest},
				{file: nestedWork, line: 7, message: "use names /src/b" + rest},
				{file: nestedWork, line: 10, message: "replace example.com/c names ../../c" + rest},
			},
		},
	} {
		got, err := outsidePaths(c.file, []byte(c.contents))
		if err != nil {
			t.Errorf("%s: %v", name, err)
		}

		if !slices.Equal(got, c.want) {
			t.Errorf("%s: outsidePaths = %+v, want %+v", name, got, c.want)
		}
	}
}

// A file that go cannot read is one the check could not judge, and the error names it.
func TestOutsidePathsUnread(t *testing.T) {
	for _, file := range []string{nestedMod, nestedWork} {
		_, err := outsidePaths(file, []byte("replace example.com/a =>\n"))
		if err == nil || !strings.Contains(err.Error(), "parse "+file) {
			t.Errorf("outsidePaths(%s) = %v, want an error that names it", file, err)
		}
	}
}
