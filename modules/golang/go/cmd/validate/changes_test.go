// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"
)

// Changes that modify the unformatted file alone and keep .git are what go fmt
// wrote; any other path, or a lost .git, is a finding at the function that
// returned them, saying which.
func TestChangesFindings(t *testing.T) {
	wrote := []string{unformattedGo}

	for name, c := range map[string]struct {
		added, modified, removed []string
		lost                     bool
		want                     []string
	}{
		"what go fmt wrote": {modified: wrote},
		"nothing":           {want: []string{"modified []"}},
		"another added": {
			added: []string{"new.go"}, modified: wrote, want: []string{`added ["new.go"]`},
		},
		"another modified": {
			modified: []string{"go.mod", unformattedGo}, want: []string{`modified ["go.mod"`},
		},
		"another removed": {
			modified: wrote, removed: []string{"old.go"}, want: []string{`removed ["old.go"]`},
		},
		".git lost": {modified: wrote, lost: true, want: []string{gitFile}},
		".git removed and lost": {
			modified: wrote, removed: []string{".git/"}, lost: true,
			want: []string{`removed [".git/"]`, gitFile},
		},
	} {
		found := changesFindings(c.added, c.modified, c.removed, !c.lost)
		if len(found) != len(c.want) {
			t.Errorf("%s: changesFindings() = %v, want %d", name, found, len(c.want))

			continue
		}

		for i, f := range found {
			if f.file != fmtChanges || !strings.Contains(f.message, c.want[i]) {
				t.Errorf("%s: finding %d = %v, want one at %s saying %s",
					name, i, f, fmtChanges, c.want[i])
			}
		}
	}
}
