// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package forge

import (
	"slices"
	"testing"
)

func TestParseID(t *testing.T) {
	t.Parallel()

	for s, want := range map[string]string{
		"#250":          "github.com/o/r#250",
		"x/y.go#12":     "github.com/x/y.go#12",
		"PROJ-12":       "github.com/o/r#PROJ-12",
		"proj-12.3":     "github.com/o/r#PROJ-12.3",
		"group/sub/p#4": "github.com/group/sub/p#4",
		"https://github.com/dagger/dagger/issues/11072":   "github.com/dagger/dagger#11072",
		"https://gitlab.com/group/sub/p/-/issues/7":       "gitlab.com/group/sub/p#7",
		"https://git.example.com:8443/team/name/issues/1": "git.example.com:8443/team/name#1",
	} {
		id, err := ParseID(s, repo)
		if err != nil || id.String() != want {
			t.Errorf("ParseID(%q) = %s, %v, want %s", s, id, err, want)
		}
	}

	for _, s := range []string{
		"", "250", "#", "#0", "#01", "#x", "x#1", "PROJ", "PROJ-", "PROJ-01", "PROJ-1.",
		"issue:#250", "https://github.com/dagger/dagger/pull/1", "https://github.com/issues/1",
		"http://github.com/dagger/dagger/issues/1", "#250 and more",
	} {
		if id, err := ParseID(s, repo); err == nil {
			t.Errorf("ParseID(%q) = %s, want an error", s, id)
		}
	}
}

// Issues sort by repository, then prefix, then number.
func TestCompare(t *testing.T) {
	t.Parallel()

	want := []string{"a/b#7", "#99", "#100", "ABLE-10", "PROJ-9", "PROJ-10", "PROJ-10.1", "x/y#1"}

	ids := make([]ID, 0, len(want))
	for _, s := range want {
		ids = append(ids, ref(t, s))
	}

	got := slices.Clone(ids)
	slices.Reverse(got)
	sortIDs(got)

	if !slices.Equal(got, ids) {
		t.Errorf("sorted = %v, want %v", got, ids)
	}
}
