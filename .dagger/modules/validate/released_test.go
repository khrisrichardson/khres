// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

// TestJudgeReleased checks that a release is called for as soon as the workspace's images no
// longer reach something the release's do, and an upgrade when they reach all of it,
// told apart by vulnerability and module together.
func TestJudgeReleased(t *testing.T) {
	const (
		release = "v1.0.0"
		image   = "ghcr.io/owner/tool@sha256:0"
		module  = "example.com/m"
	)

	one := fix{id: "GO-1", module: stdlib, version: "v1.2.3"}
	two := fix{id: "GO-2", module: module, version: "v0.2.0"}
	elsewhere := fix{id: one.id, module: module, version: "v0.3.0"}
	older := fix{id: one.id, module: one.module, version: "v1.1.9"}

	for name, tt := range map[string]struct {
		shipped, built []fix
		action         string
		unfixed        bool
		says           []string
	}{
		"nothing shipped":   {action: actionNone, says: []string{release, image, "yet: 0"}},
		"only unfixed":      {unfixed: true, action: actionNone, says: []string{"yet: 1", "GO-9"}},
		"built has another": {built: []fix{two}, action: actionNone},
		"all cleared": {
			shipped: []fix{one, two}, action: actionRelease, says: []string{one.id, two.id, image},
		},
		"some cleared": {
			shipped: []fix{one, two}, built: []fix{two}, action: actionRelease,
			says: []string{one.id, two.id, "clears: 1", "first: 1"},
		},
		"none cleared": {
			shipped: []fix{one}, built: []fix{one}, action: actionUpgrade,
			says: []string{one.id, "clears: 0", "first: 1"},
		},
		"another of its module's": {
			shipped: []fix{one}, built: []fix{{id: "GO-3", module: one.module}}, action: actionRelease,
		},
		"another module's":       {shipped: []fix{one}, built: []fix{elsewhere}, action: actionRelease},
		"fixed by more versions": {shipped: []fix{one}, built: []fix{older}, action: actionUpgrade},
	} {
		t.Run(name, func(t *testing.T) {
			shipped := make([]shippedFix, 0, len(tt.shipped))
			for _, f := range tt.shipped {
				shipped = append(shipped, shippedFix{fix: f, image: image})
			}

			var unfixed []shippedFix
			if tt.unfixed {
				unfixed = []shippedFix{{id: "GO-9", image: image}}
			}

			got := judgeReleased(release, []string{image}, shipped, unfixed, tt.built)
			if got.Action != tt.action || got.Release != release {
				t.Errorf("judgeReleased = %s of %s, want %s of %s", got.Action, got.Release, tt.action, release)
			}

			for _, want := range tt.says {
				if !strings.Contains(got.Summary, want) {
					t.Errorf("summary = %q, want it to mention %q", got.Summary, want)
				}
			}
		})
	}
}

// TestJudgeAdds checks that a release is held back for each vulnerability the one before
// it does not reach, told apart by module as well as by name, and for no other.
func TestJudgeAdds(t *testing.T) {
	one := fix{id: "GO-1", module: stdlib, version: "v1.27.1"}
	two := fix{id: "GO-2", module: stdlib, version: "v1.27.2"}
	elsewhere := fix{id: one.id, module: "example.com/other", version: "v0.4.0"}
	later := fix{id: one.id, module: one.module, version: "v1.27.9"}

	for name, tt := range map[string]struct {
		built, shipped []fix
		// adds is how many it fails naming, and kept how many it returns.
		adds, kept int
		// says is what the failure or the summary mentions, and not what neither may.
		says, not string
	}{
		"nothing reached":    {},
		"nothing any longer": {shipped: []fix{one}, not: one.id},
		"all shipped": {
			built: []fix{one}, shipped: []fix{one, two},
			kept: 1, says: one.id, not: two.id,
		},
		"one added": {
			built: []fix{one, two}, shipped: []fix{one},
			adds: 1, says: two.version, not: one.id,
		},
		"another module's": {
			built: []fix{elsewhere}, shipped: []fix{one},
			adds: 1, says: elsewhere.module,
		},
		"fixed by another version": {
			built: []fix{later}, shipped: []fix{one},
			kept: 1, says: later.version,
		},
		"reached by two images": {built: []fix{one, two, one}, adds: 2, says: two.id},
		"no release before":     {built: []fix{one}, adds: 1, says: one.id},
	} {
		t.Run(name, func(t *testing.T) {
			shipped := make([]shippedFix, len(tt.shipped))
			for i, f := range tt.shipped {
				shipped[i] = shippedFix{fix: f}
			}

			got, err := judgeAdds(tt.built, shipped)
			if errors.Is(err, errAdds) != (tt.adds > 0) {
				t.Fatalf("judgeAdds error = %v, want it to name %d", err, tt.adds)
			}

			if err != nil {
				got = err.Error()
			}

			if count := fmt.Sprintf(": %d\n", tt.adds+tt.kept); !strings.Contains(got, count) {
				t.Errorf("judgeAdds says %q, want it to count %q", got, count)
			}

			if !strings.Contains(got, tt.says) {
				t.Errorf("judgeAdds says %q, want it to mention %q", got, tt.says)
			}

			if tt.not != "" && strings.Contains(got, tt.not) {
				t.Errorf("judgeAdds says %q, want no mention of %q", got, tt.not)
			}
		})
	}
}
