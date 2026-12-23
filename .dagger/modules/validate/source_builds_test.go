// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
)

// TestJudgeBuild checks that a build fails for each vulnerability it reaches,
// saying what fixes it, a floor or the workspace's Go, or that nothing does.
func TestJudgeBuild(t *testing.T) {
	const (
		file     = "modules/example/widget/cmd/widget/tool.yaml"
		firstID  = "GO-2026-1"
		secondID = "GO-2026-2"
		thirdID  = "GO-2026-3"
	)

	floor := fix{firstID, "example.com/parser", "v1.2.3"}
	standard := fix{secondID, stdlib, "v1.27.6"}

	for name, c := range map[string]struct {
		fixes   []fix
		unfixed []string
		wants   []string
	}{
		"clean": {},
		"floor": {
			fixes: []fix{floor},
			wants: []string{firstID, "example.com/parser v1.2.3", "floor that builds with it"},
		},
		"standard library": {
			fixes: []fix{standard},
			wants: []string{secondID, "Go 1.27.6", "workspace's Go pin", "no floor can fix"},
		},
		"unfixed": {
			unfixed: []string{thirdID, "GO-2026-4"},
			wants:   []string{thirdID + ", which no tagged release fixes", "GO-2026-4", "no way to accept"},
		},
		"both at once": {
			fixes: []fix{floor, standard}, unfixed: []string{thirdID},
			wants: []string{firstID, secondID, thirdID},
		},
	} {
		t.Run(name, func(t *testing.T) {
			run := outcome.NewRun("validate source-builds", "test")
			judgeBuild(run, file, c.fixes, c.unfixed)

			if how := run.Artifacts[0].Properties.Properties[outcome.Examined]; how !=
				outcome.ExaminedGiven {
				t.Errorf("the record is %v, want given: what builds it does not say it read it", how)
			}

			want := len(c.fixes) + len(c.unfixed)

			err := outcome.Err(run)
			if (err != nil) != (want > 0) || len(run.Results) != want {
				t.Fatalf("%d vulnerabilities gave %d results and %v", want, len(run.Results), err)
			}

			var said strings.Builder
			for _, r := range run.Results {
				said.WriteString(*r.Message.Text + "\n")
			}

			for _, want := range c.wants {
				if !strings.Contains(said.String(), want) {
					t.Errorf("results = %q, want %q", said.String(), want)
				}
			}
		})
	}
}
