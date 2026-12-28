// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package attributes

import (
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// judged is the file the target asks about.
const judged = "judged.go"

// FuzzGenerated checks that a .gitattributes is read a line at a time: whatever the rest
// of it holds, macros in terms of each other too, a last line that names a file decides
// whether that file is generated.
func FuzzGenerated(f *testing.F) {
	for _, contents := range []string{
		"*.gen.go linguist-generated\n",
		"\ufeff# a comment\n*.go -linguist-generated=true\n",
		"[attr]gen linguist-generated\n*.go gen\n",
		"[attr]a b\n[attr]b a\n* a\n",
		"[attr]linguist-generated -linguist-generated\n",
		"\"a b\" linguist-generated\n!*.go gen\n[attr]\n",
	} {
		f.Add(contents)
	}

	f.Fuzz(func(t *testing.T, contents string) {
		// A macro may say what the attribute below means.
		if strings.Contains(contents, macroPrefix) {
			_, _ = rulesOf(t, contents)

			return
		}

		for line, want := range map[string]bool{
			"\n/" + judged + " gitlab-generated=true linguist-generated=true": true,
			"\n/" + judged + " -gitlab-generated -linguist-generated":         false,
		} {
			rules, err := rulesOf(t, contents+line)
			if err != nil {
				t.Fatal(err)
			}

			if got := rules.Generated(judged); got != want {
				t.Errorf("Generated = %t after %q, want %t", got, line, want)
			}
		}
	})
}

// rulesOf returns the rules of a tree whose one .gitattributes holds contents, having
// asked them of a file.
func rulesOf(t *testing.T, contents string) (*Rules, error) {
	t.Helper()

	rules, err := Read(t.Context(), tree.Files{".gitattributes": contents, judged: ""})
	if err == nil {
		rules.Generated(judged)
	}

	return rules, err
}
