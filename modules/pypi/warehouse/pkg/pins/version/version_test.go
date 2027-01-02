// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package version_test

import (
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/pypi/warehouse/pkg/pins/version"
)

const (
	release, post, next = "1.0", "1.0-1", "1.0.1"
	// dated is a version from before PEP 440.
	dated = "2004d"
)

// ordered are versions in the order of PEP 440, those of its own examples first: each is below
// each that follows it in its list.
var ordered = [][]string{
	{
		"1.dev0", "1.0.dev456", "1.0a1", "1.0a2.dev456", "1.0a12.dev456", "1.0a12", "1.0b1.dev456",
		"1.0b2", "1.0b2.post345.dev456", "1.0b2.post345", "1.0rc1.dev456", "1.0rc1", release,
		"1.0+abc.5", "1.0+abc.7", "1.0+5", "1.0.post456.dev34", "1.0.post456", "1.0.15", "1.1.dev1",
	},
	{"0.9", next, "1.9", "1.10", "1.10.0.1", "2024.1.5", "2024.10.1", "1!0.1"},
	{release, post, "1.0.post2", next},
}

// Each of two versions is above or below the other as PEP 440 has them, from either side.
func TestCompare(t *testing.T) {
	for _, list := range ordered {
		for i, a := range list {
			for k, b := range list {
				got, err := version.Compare(a, b)
				if err != nil || got < 0 != (i < k) || got > 0 != (i > k) {
					t.Errorf("Compare(%s, %s) = %d, %v", a, b, got, err)
				}
			}
		}
	}
}

// What is no version has no order, and is never equal to another, whichever of the two it is.
func TestCompare_Refuses(t *testing.T) {
	for _, other := range []string{"", "latest", ">=1.0", "1.*", dated, "1.0 1.1", "1.0-beta-x"} {
		for _, of := range [][2]string{{other, release}, {release, other}, {other, other}} {
			if got, err := version.Compare(of[0], of[1]); err == nil ||
				!strings.Contains(err.Error(), "is no version of a Python package") {
				t.Errorf("Compare(%q, %q) = %d, %v; want it refused", of[0], of[1], got, err)
			}
		}
	}
}

// One version has many spellings, and one that PEP 440 can't read has its own alone.
func TestSame(t *testing.T) {
	for _, of := range []struct {
		a, b string
		want bool
	}{
		{release, "1.0.0", true},
		{"v1.0", release, true},
		{"1.0-alpha.1", "1.0a1", true},
		{post, "1.0.post1", true},
		{"2024.01.05", "2024.1.5", true},
		{dated, dated, true},
		{release, next, false},
		{release, "1.0+local", false},
		{dated, "2004e", false},
		{dated, "2004", false},
	} {
		if version.Same(of.a, of.b) != of.want || version.Same(of.b, of.a) != of.want {
			t.Errorf("Same(%s, %s) is not %t", of.a, of.b, of.want)
		}
	}
}

// The version of each kind of file that pip installs is read from its name.
func TestOf(t *testing.T) {
	isName := func(name string) bool {
		return strings.ReplaceAll(strings.ToLower(name), "_", "-") == "my-tool"
	}

	for file, want := range map[string]string{
		"my_tool-1.0-py3-none-any.whl":                release,
		"my_tool-1.0-2-cp314-cp314-manylinux2014.whl": release,
		"My_Tool-1.0+cu128-cp314-cp314-win_amd64.whl": "1.0+cu128",
		"my-tool-1.0b2.tar.gz":                        "1.0b2",
		"my_tool-1.0.zip":                             release,
		"my-tool-1.0-1.tar.bz2":                       post,
		"other-1.0-py3-none-any.whl":                  "",
		"my-1.0.tar.gz":                               "",
		"my_tool-1.0.tar.gz.asc":                      "",
		"my-tool-1.0.win32-py3.14.exe":                "",
		"my_tool.whl":                                 "",
		"my_tool-1.0.whl":                             "",
	} {
		if got, ok := version.Of(file, isName); got != want || ok != (want != "") {
			t.Errorf("Of(%s) = %q, %t; want %q", file, got, ok, want)
		}
	}
}
