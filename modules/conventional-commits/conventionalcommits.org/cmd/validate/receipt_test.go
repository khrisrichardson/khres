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

// HEAD is clean when it breaks no rule and findings when it breaks one, located
// at the commit; it always examines the commit.
func TestJudgeCommit(t *testing.T) {
	for _, c := range []struct {
		name  string
		found []violation
		want  outcome.Outcome
	}{
		{"clean", nil, outcome.Clean},
		{"a broken rule", []violation{{"header", errors.New("no type")}}, outcome.Findings},
	} {
		t.Run(c.name, func(t *testing.T) {
			run := outcome.NewRun(commits, "xxh3:0000000000000000")
			judgeCommit(run, headURI, c.found)

			if got := outcome.Of(run); got != c.want {
				t.Errorf("outcome = %v, want %v", got, c.want)
			}

			if len(run.Artifacts) != 1 {
				t.Errorf("artifacts = %d, want 1", len(run.Artifacts))
			}

			for _, r := range run.Results {
				if uri := *r.Locations[0].PhysicalLocation.ArtifactLocation.URI; uri != headURI {
					t.Errorf("location = %s, want %s", uri, headURI)
				}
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
