// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package ignore_test

import (
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/ignore"
)

// The entries of the deepest .gitignore decide before those above it, the last
// that matches first, each as Git reads it. tree/checkout holds the rules to
// Git itself.
func TestIgnores(t *testing.T) {
	var rules ignore.Rules

	rules.Add("", "\ufeffbuild/\n*.log\n!keep.log\n#hash\n\\#kept\n\\!bang\n"+
		"/top\nend \nspace\\ \ncr\r\n[open\nout/**\nslash\\\n")
	rules.Add("a/", "!*.log\n/only\n")

	for name, want := range map[string]bool{
		"x.log": true, "b/x.log": true, "keep.log": false, "a/x.log": false, "a/b/x.log": false,
		"#hash": false, "#kept": true, "!bang": true, "top": true, "b/top": false,
		"end": true, "end ": false, "space ": true, "space": false, "cr": true, "[open": false,
		"build": false, "a/only": true, "only": false, "a/b/only": false, "ab/only": false,
		"out": false, "out/x/y": true, "slash": false, "slash ": false, `slash\`: false,
	} {
		if got := rules.Ignores(name, false); got != want {
			t.Errorf("Ignores(%q) = %v, want %v", name, got, want)
		}
	}

	if !rules.Ignores("build", true) || !rules.Ignores("a/build", true) {
		t.Error("an entry with a trailing slash does not ignore a directory")
	}
}
