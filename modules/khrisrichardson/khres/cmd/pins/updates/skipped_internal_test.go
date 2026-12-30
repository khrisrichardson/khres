// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package updates

import (
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
)

// A pin is left to something else by a rule that disables it, or as a private module's, and
// by neither when the rule's day has passed.
func TestSkipped(t *testing.T) {
	const (
		rule    = "- description: a script moves it\n  enabled: false\n  "
		widget  = "pkg:npm/widget"
		because = "update-policy.yaml leaves it to something else, by enabled: false: " +
			"a script moves it"
	)

	stated := tree.Files{File: "env:\n  GOPRIVATE: example.com/Team\npackageRules:\n" +
		rule + "matchDepNames: [" + widget + "]\n  matchFileNames: [" + aFile + "]\n" +
		rule + "matchDepNames: [pkg:npm/passed]\n  matchJsonata: [\"$now() < '2020-01-01'\"]\n"}

	skipped, err := Skipped(t.Context(), stated, passes)
	if err != nil {
		t.Fatal(err)
	}

	for name, c := range map[string]struct {
		purl, file, want string
	}{
		"in the rule's file":      {widget, aFile, because},
		"in another":              {widget, bFile, ""},
		"by a rule that passed":   {"pkg:npm/passed", aFile, ""},
		"of a private module":     {"pkg:golang/example.com/team/lib", bFile, IsPrivate},
		"of a public Go module":   {"pkg:golang/example.com/other", bFile, ""},
		"no rule or name matches": {"pkg:npm/other", aFile, ""},
	} {
		if got := skipped(&marker.Pin{Purl: c.purl, File: c.file}); got != c.want {
			t.Errorf("a pin %s: Skipped = %q; want %q", name, got, c.want)
		}
	}

	stated[File] = notARule
	if _, err := Skipped(t.Context(), stated, passes); err == nil {
		t.Error("Skipped of an option that is not a rule's: want an error")
	}
}
