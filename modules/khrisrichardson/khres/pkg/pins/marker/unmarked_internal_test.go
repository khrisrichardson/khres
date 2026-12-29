// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package marker

import (
	"regexp"
	"slices"
	"testing"
)

// A value that a digest or a full commit fixes is found where it stands when it
// has no marker, and no other value is.
func TestUnmarked(t *testing.T) {
	const (
		image  = "ghcr.io/o/x:v1@sha256:" + sha256Hex
		action = "actions/cache/save@" + sha1Hex
	)

	for name, tt := range map[string]struct {
		file, contents string
		want           []Value
	}{
		"an image in YAML": {yamlFile, "a: 1\nimage: " + image + "\n", []Value{{2, image}}},
		"an image in Go": {
			goFile, "package a\n\nconst image = \"" + image + "\"\n", []Value{{3, image}},
		},
		"an image by digest alone": {
			yamlFile, "image: ghcr.io/o/x@sha256:" + sha256Hex + "\n",
			[]Value{{1, "ghcr.io/o/x@sha256:" + sha256Hex}},
		},
		"a version at a digest, among others": {
			yamlFile, "- 1.0.0\n- v1@sha256:" + sha256Hex + " # why\n",
			[]Value{{2, "v1@sha256:" + sha256Hex}},
		},
		"a tag at a commit": {
			goFile, "package a\n\nvar v = []string{\n\t`v1@sha1:" + sha1Hex + "`,\n}\n",
			[]Value{{4, "v1@sha1:" + sha1Hex}},
		},
		"an image, and an Action in a later document": {
			yamlFile, "a: " + image + "\n---\nsteps:\n  - uses: " + action + "\n",
			[]Value{{1, image}, {4, action}},
		},
		"an Action": {yamlFile, "- uses: " + action + "\n", []Value{{1, action}}},
		"one of two": {
			yamlFile,
			"a: v1@sha256:" + sha256Hex + " # pin: " + npm + "\nb: v1@sha256:" + sha256Hex + "\n",
			[]Value{{2, "v1@sha256:" + sha256Hex}},
		},
		"a marked one in Go": {
			goFile, "package a\n\nconst v = \"v1@sha256:" + sha256Hex + "\" // pin: " + npm + "\n", nil,
		},
		"a key": {yamlFile, image + ": 1\n", nil},
		"a key in Go": {
			goFile, "package a\n\nvar v = map[string]int{\"" + image + "\": 1}\n", nil,
		},
		"a comment":       {goFile, "package a\n\n// " + image + "\nconst v = 1\n", nil},
		"a digest alone":  {yamlFile, "a: sha256:" + sha256Hex + "\nb: " + sha1Hex + "\n", nil},
		"a short commit":  {yamlFile, "uses: actions/cache@" + sha1Hex[:39] + "\n", nil},
		"a longer digest": {yamlFile, "image: " + image + "0\n", nil},
		"no repository":   {yamlFile, "a: v1@" + sha1Hex + "\n", nil},
		"inside a script": {yamlFile, "run: docker pull " + image + "\n", nil},
		"a module in TOML": {
			tomlFile, "# why\n[a]\nsource = \"" + module + "\"\nb = 1\n", []Value{{3, module}},
		},
		"a marked module in TOML": {tomlFile, "a = \"" + module + "\" # pin: " + repository + "\n", nil},
		"another file type":       {"a/README.md", "image: " + image + "\n", nil},
	} {
		got, err := Unmarked(tt.file, tt.contents)
		if err != nil || !slices.Equal(got, tt.want) {
			t.Errorf("%s: Unmarked = %v, %v, want %v", name, got, err, tt.want)
		}

		// A search for FixedSearch leaves out no file that holds one.
		if len(tt.want) > 0 && !regexp.MustCompile(FixedSearch).MatchString(tt.contents) {
			t.Errorf("%s: FixedSearch does not match %q", name, tt.contents)
		}
	}
}

// A file that does not parse, or whose marker cannot be read, is an error that
// names it.
func TestUnmarkedUnreadable(t *testing.T) {
	for _, tt := range []struct{ file, contents string }{
		{yamlFile, "a: [x@sha256:" + sha256Hex + "\n"},
		{goFile, "const v = \"x@sha256:" + sha256Hex + "\"\n"},
		{yamlFile, "a: 1.0.0 # pin: npm/x\n"},
		{tomlFile, "a = x@sha256:" + sha256Hex + "\n"},
	} {
		got, err := Unmarked(tt.file, tt.contents)
		if err == nil || !regexp.MustCompile("^"+tt.file+": ").MatchString(err.Error()) || got != nil {
			t.Errorf("Unmarked(%q) = %v, %v, want an error that names the file", tt.contents, got, err)
		}
	}
}
