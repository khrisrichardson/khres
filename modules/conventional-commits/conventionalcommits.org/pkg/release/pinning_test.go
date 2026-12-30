// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package release_test

import (
	"testing"

	"github.com/khrisrichardson/khres/modules/conventional-commits/conventionalcommits.org/pkg/release"
)

// The section says how to pin each kind of module the release has, and names each that left
// its directory: with the directory that has its name now, and as gone when none has, or when
// more than one does.
func TestPinning(t *testing.T) {
	const (
		dagger  = "- **A Dagger module:** `example.com/o/r/<directory>@<commit>`\n"
		library = "- **A Go module:** `go get example.com/o/r/<directory>@<commit>`, with each " +
			"other Go module of this repository that it requires, at the same commit. None below the " +
			"root has a tag of its own, so `go get` finds none of those at v0.2.0.\n"

		one, two = "one", "two"

		title = "## Pinning this release\n\n"
		how   = title + "This release is the commit `abc`. Pin a module by its directory and that " +
			"commit:\n\n"
		left = "These are no longer where v0.1.0 has them:\n\n| Module | In v0.1.0 | Now |\n" +
			"| :--- | :--- | :--- |\n"
	)

	type modules = release.Modules

	for name, c := range map[string]struct {
		now, before modules
		want        string
	}{
		"no module": {},
		"the same modules": {
			modules{map[string]string{"a": one}, []string{"b"}},
			modules{map[string]string{"a": one}, []string{"b"}},
			how + dagger + library,
		},
		"no Go module":     {modules{Dagger: map[string]string{"a": one}}, modules{}, how + dagger},
		"no Dagger module": {modules{Libraries: []string{"b"}}, modules{}, how + library},
		"some moved, some gone": {
			modules{Dagger: map[string]string{"new/a": one, "x": two, "y": two}},
			modules{map[string]string{"z": "three", "old/a": one, "old/b": two}, []string{"d", "c"}},
			how + dagger + "\n" + left +
				"| Dagger module `one` | `old/a` | `new/a` |\n" +
				"| Dagger module `two` | `old/b` | gone |\n" +
				"| Dagger module `three` | `z` | gone |\n" +
				"| Go module | `c` | not there |\n| Go module | `d` | not there |\n",
		},
		"all gone": {
			modules{},
			modules{Dagger: map[string]string{"a": one}},
			title + left + "| Dagger module `one` | `a` | gone |\n",
		},
		"another name in the same directory": {
			modules{Dagger: map[string]string{"a": two}},
			modules{Dagger: map[string]string{"a": one}},
			how + dagger,
		},
	} {
		got := release.Pinning("example.com/o/r", "v0.2.0", "abc", "v0.1.0", c.now, c.before)
		if got != c.want {
			t.Errorf("%s: got\n%s\nwant\n%s", name, got, c.want)
		}
	}
}
