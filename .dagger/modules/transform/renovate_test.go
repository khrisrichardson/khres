// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// A commit pinned alone is given its tag, from tags read once for each repository. A
// repository whose tags cannot be read costs its own pins, which say why.
func TestRenovatePins(t *testing.T) {
	commit, engine := strings.Repeat("a", 40), strings.Repeat("0", 64)
	action := func(name string) string {
		return "- uses: example/" + name + "@" + commit + " # pin: pkg:github/example/" + name + "\n"
	}
	source := tree.Files{
		"a/action.yaml": action("tool") + action("tool") + action("gone") + action("gone"),
		"b/env.yaml": "A: 1.0.0 # pin: pkg:npm/widget\n" +
			"B: registry.example/engine:v1@sha256:" + engine +
			" # pin: pkg:oci/engine?repository_url=registry.example/engine" +
			" # kpt-set: registry.example/engine:${dagger.toml}@${dagger.toml@digest}\n",
	}
	unreadable := errors.New("no such repository")

	var asked []string

	pins, err := renovatePins(t.Context(), source,
		func(_ context.Context, url string) (map[string]string, error) {
			asked = append(asked, url)
			if strings.HasSuffix(url, "/gone") {
				return nil, unreadable
			}

			return map[string]string{"v1.2.3": commit}, nil
		})
	if err != nil {
		t.Fatal(err)
	}

	slices.Sort(asked)

	if !slices.Equal(asked, []string{
		"https://github.com/example/gone", "https://github.com/example/tool",
	}) {
		t.Errorf("read the tags of %q; want each repository once", asked)
	}

	type known struct{ tag, follows, why string }

	want := map[string]known{
		"pkg:github/example/tool": {tag: "v1.2.3"},
		"pkg:github/example/gone": {why: unreadable.Error()},
		"pkg:npm/widget":          {},
		"pkg:oci/engine?repository_url=registry.example/engine": {follows: "dagger.toml"},
	}

	for i := range pins {
		got := known{tag: pins[i].Tag, follows: pins[i].Follows}
		if pins[i].Untold != nil {
			got.why = pins[i].Untold.Error()
		}

		if got != want[pins[i].Written] {
			t.Errorf("%s: %+v; want %+v", pins[i].Written, got, want[pins[i].Written])
		}
	}

	if len(pins) != 6 {
		t.Errorf("%d pins, want 6", len(pins))
	}
}
