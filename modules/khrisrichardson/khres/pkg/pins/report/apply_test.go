// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package report_test

import (
	"context"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/apply"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/report"
)

// apply reads the report as it is meant: it moves the pins that move and no other,
// and the one that could not be looked up is all it could not judge.
func TestWriteApplies(t *testing.T) {
	const next = "v2.0.0"

	commit := strings.Repeat("a", 40)
	line := func(name string) string {
		return "PIN: v1.0.0@sha1:" + commit + " # pin: pkg:github/o/" + name + "\n"
	}
	source := tree.Files{}
	states := map[string]report.State{
		"moves": report.Moves, "held": report.Held, "current": report.Current,
		"follows": report.Follows, "unreadable": report.Unreadable,
	}

	for name := range states {
		source[name+".yaml"] = line(name)
	}

	marked, err := pins.Marked(t.Context(), source)
	if err != nil {
		t.Fatal(err)
	}

	found := make([]report.Found, len(marked))
	for i := range marked {
		to := marked[i]
		to.Version, to.Digest = next, strings.Repeat("b", 40)
		found[i] = report.Found{
			Pin: marked[i], State: states[strings.TrimSuffix(marked[i].File, ".yaml")], To: to,
		}
	}

	text, err := report.Write(found, nil)
	if err != nil {
		t.Fatal(err)
	}

	got, err := apply.Run(t.Context(), source, text, &apply.Lookups{
		Commit: func(context.Context, string, string) (string, bool, error) {
			return strings.Repeat("b", 40), true, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	if moved := slices.Collect(maps.Keys(got.Written)); !slices.Equal(moved, []string{"moves.yaml"}) ||
		!strings.Contains(got.Written["moves.yaml"], next+"@sha1:bbbb") {
		t.Errorf("apply wrote %q; want moves.yaml alone", got.Written)
	}

	if len(got.Refused) != 0 || len(got.Unjudged) != 1 ||
		!strings.Contains(got.Unjudged[0], "unreadable") {
		t.Errorf("apply refused %+v and could not judge %q; want the unreadable one alone",
			got.Refused, got.Unjudged)
	}
}
