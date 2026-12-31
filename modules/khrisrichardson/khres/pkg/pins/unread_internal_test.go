// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package pins

import (
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/kptdev/krm-functions-catalog/pkg/krmignore"
)

// A marker that is not read is found in every kind of file, and one that is, or that a
// document shows, is not.
func TestMisread(t *testing.T) {
	const (
		mark = "# pin: pkg:npm/x\n"
		bad  = "bad.toml"
		// script writes a file that holds a marker.
		script = "b/write.sh"
	)

	source := tree.FS{FS: fstest.MapFS{}}
	files := source.FS.(fstest.MapFS) //nolint:forcetypeassert // it is one, a line above

	for name, contents := range map[string]string{
		krmignore.File:         "stale\n",
		"a.yaml":               "a: v1 " + mark,
		bad:                    "a = 1 " + mark,
		script:                 "cat <<EOF\nA=v1 " + mark + "EOF\n",
		"b/Dockerfile":         mark + "ARG A=v1\n",
		"b/tool":               "A=v1 " + mark,
		"b/main.lua":           "a = 'v1' -- pin: pkg:npm/x\n",
		"b/main.rs":            "const A: &str = \"v1\"; //pin: pkg:npm/x\n",
		"b/index.html":         "<!-- pin: pkg:npm/x -->\n",
		"README.md":            "a: v1 " + mark,
		"b/files.txtar":        "a: v1 " + mark,
		"a_test.go":            "package a // pin: pkg:npm/x\n",
		"stale/tool":           "A=v1 " + mark,
		"b/words":              "the marker, pin: pkg:npm/x\n",
		"b/spin":               "# spin: pkg:npm/x\n",
		"setter.yaml":          "a: v1 # kpt-set: ${b}\n",
		"b/pinned/versions.nu": "let a = 'v1' # pin:pkg:npm/x\n",
	} {
		files[name] = &fstest.MapFile{Data: []byte(contents)}
	}

	examined, found, err := Misread(t.Context(), source)
	if err != nil {
		t.Fatal(err)
	}

	unread := []string{"b/index.html", "b/main.lua", "b/main.rs", "b/pinned/versions.nu", "b/tool"}

	want := slices.Concat([]string{"a.yaml", "b/Dockerfile", script, bad}, unread)
	if !slices.Equal(examined, want) {
		t.Errorf("Misread examined %q; want %q", examined, want)
	}

	wrong := make([]string, 0, len(found))

	for _, f := range found {
		wrong = append(wrong, f.File)

		if !strings.HasPrefix(f.Message, f.File+": ") {
			t.Errorf("Misread says of %s: %s; want its name first", f.File, f.Message)
		}
	}

	if want := slices.Concat([]string{script, bad}, unread); !slices.Equal(wrong, want) {
		t.Errorf("Misread found %q; want %q", wrong, want)
	}
}
