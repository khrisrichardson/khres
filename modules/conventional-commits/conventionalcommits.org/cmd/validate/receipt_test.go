// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"testing"
	"testing/fstest"

	"github.com/khrisrichardson/khres/modules/conventional-commits/conventionalcommits.org/pkg/release"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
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
				t.Fatalf("artifacts = %d, want 1", len(run.Artifacts))
			}

			if how := run.Artifacts[0].Properties.Properties[outcome.Examined]; how !=
				outcome.ExaminedReported {
				t.Errorf("the commit is %v, want reported", how)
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
	found, err := checkMessage("not a header\n", nil, []string{"docs/decisions/0001-x.md"},
		release.Tracker{})
	if err != nil {
		t.Fatal(err)
	}

	rules := make([]string, 0, len(found))
	for _, v := range found {
		rules = append(rules, v.rule)
	}

	if len(rules) < 2 || rules[0] != "header" || rules[len(rules)-1] != "decision-reason" {
		t.Errorf("rules = %v, want header first and decision-reason last", rules)
	}
}

// In a repository that keeps its issues as Backlog.md's tasks, a commit names
// one of them by ID. One it does not have breaks a rule, and one with another
// prefix leaves the commit unjudged.
func TestCheckMessageFindsTasks(t *testing.T) {
	tracker, err := issueTracker(t.Context(), tree.FS{FS: fstest.MapFS{
		"backlog/config.yml":             {Data: []byte("task_prefix: proj\n")},
		"backlog/tasks/proj-12 - Fix.md": {},
	}})
	if err != nil {
		t.Fatal(err)
	}

	for issue, want := range map[string]struct {
		broken   int
		unjudged bool
	}{
		"PROJ-12": {}, "PROJ-13": {broken: 1}, "#12": {broken: 1}, "OTHER-12": {unjudged: true},
	} {
		trailers := []release.Trailer{{Key: release.Refs, Value: issue}}

		found, err := checkMessage("fix: mend it\n\nWhy.\n\nRefs: "+issue+"\n", trailers, nil, tracker)
		if len(found) != want.broken || (err != nil) != want.unjudged {
			t.Errorf("%s: checkMessage = %v, %v, want %+v", issue, found, err, want)
		}
	}
}

// A repository with no such tasks keeps its issues on GitHub.
func TestIssueTrackerOnGitHub(t *testing.T) {
	tracker, err := issueTracker(t.Context(), tree.FS{FS: fstest.MapFS{"README.md": {}}})
	if err != nil || tracker.Prefix != "" {
		t.Errorf("issueTracker = %+v, %v, want GitHub's", tracker, err)
	}
}
