// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package apply

import (
	"context"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
)

// A pin that something else moves stays whatever the report says of it, which the result
// says, and its failed lookup is no fault. One entry about two files still says that the
// other file's pin could not be judged.
func TestRunSkipped(t *testing.T) {
	const otherFile = "other/env.yaml"

	line := "ONE: " + familyAt + " # pin: " + oneMember + "\n"
	source := tree.Files{groupFile: line, otherFile: line}
	both := func(string) bool { return true }
	first := func(file string) bool { return file == groupFile }

	for name, c := range map[string]struct {
		entry    string
		skips    func(file string) bool
		held     int
		says     string
		unjudged int
	}{
		"offered a version": {
			entry: dep(t, oneMember, familyAt, "", offer{familyNext, ""}), skips: both,
			held: 2, says: familyNext + " waits: " + whySkipped,
		},
		"with one held back": {
			entry: held(t, dep(t, oneMember, familyAt, "", offer{familyNext, ""})), skips: both,
			held: 2, says: familyNext + " waits: " + whySkipped,
		},
		"current":       {entry: dep(t, oneMember, familyAt, ""), skips: both},
		"not looked up": {entry: (&member{at: familyAt, fails: true}).entry(t, oneMember), skips: both},
		"not looked up, and one of two is another's": {
			entry: (&member{at: familyAt, fails: true}).entry(t, oneMember), skips: first, unjudged: 1,
		},
		"offered a version, and one of two is another's": {
			entry: dep(t, oneMember, familyAt, "", offer{familyNext, ""}), skips: first,
			held: 2, says: whySkipped,
		},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := Run(t.Context(), source, reportOf(c.entry), &Lookups{
				Skipped: func(pin *marker.Pin) string {
					if c.skips(pin.File) {
						return whySkipped
					}

					return ""
				},
				Versions: map[string]ReadVersion{npm: func(
					context.Context, string, string,
				) (Standing, error) {
					t.Error("asked about a pin that something else moves")

					return Standing{}, nil
				}},
			})
			if err != nil {
				t.Fatal(err)
			}

			if len(got.Written)+len(got.Refused) > 0 || len(got.Held) != c.held ||
				len(got.Unjudged) != c.unjudged {
				t.Fatalf("Result = %+v; want %d held and %d unjudged", got, c.held, c.unjudged)
			}

			for _, kept := range got.Held {
				if kept.Rule != RulePolicy || !strings.HasSuffix(kept.Message, c.says) {
					t.Errorf("Held %+v; want %s to say %q", kept, RulePolicy, c.says)
				}
			}
		})
	}
}
