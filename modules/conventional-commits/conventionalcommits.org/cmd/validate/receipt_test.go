// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
)

// headURI names the commit the tests judge.
const headURI = "git:0123456789abcdef0123456789abcdef01234567"

// HEAD is clean when it breaks no rule and conform agrees, findings when it
// breaks one or conform's types disagree; it always examines the commit, and
// .conform.yaml only when it read one.
func TestJudgeCommit(t *testing.T) {
	broken := []violation{{rule: "header", err: errors.New("no type")}}
	disagree := conformCheck{read: true, disagree: errors.New("types differ")}

	for _, c := range []struct {
		name      string
		conform   conformCheck
		found     []violation
		want      outcome.Outcome
		artifacts int
		at        string
	}{
		{"clean, no conform", conformCheck{}, nil, outcome.Clean, 1, ""},
		{"clean, conform agrees", conformCheck{read: true}, nil, outcome.Clean, 2, ""},
		{"a broken rule", conformCheck{}, broken, outcome.Findings, 1, headURI},
		{"conform disagrees", disagree, nil, outcome.Findings, 2, conformFile},
	} {
		t.Run(c.name, func(t *testing.T) {
			run := outcome.NewRun(commits, "xxh3:0000000000000000")
			judgeCommit(run, headURI, c.conform, c.found)

			if got := outcome.Of(run); got != c.want {
				t.Errorf("outcome = %v, want %v", got, c.want)
			}

			if len(run.Artifacts) != c.artifacts {
				t.Errorf("artifacts = %d, want %d", len(run.Artifacts), c.artifacts)
			}

			if c.at == "" {
				return
			}

			if uri := *run.Results[0].Locations[0].PhysicalLocation.ArtifactLocation.URI; uri != c.at {
				t.Errorf("location = %s, want %s", uri, c.at)
			}
		})
	}
}

// Each rule a message breaks is a violation of its own, so the receipt names
// every one.
func TestCheckMessageNamesEachRule(t *testing.T) {
	found := checkMessage("not a header\n", nil, []string{"docs/decisions/0001-x.md"})

	rules := make([]string, 0, len(found))
	for _, v := range found {
		rules = append(rules, v.rule)
	}

	if len(rules) < 2 || rules[0] != "header" || rules[len(rules)-1] != "decision-reason" {
		t.Errorf("rules = %v, want header first and decision-reason last", rules)
	}
}
