// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
)

// posted finds nothing in the documented ID, a finding by its rule in a
// factory that refuses, never answers or answers otherwise, and is why curl
// could not run for any other status.
func TestPosted(t *testing.T) {
	for name, tc := range map[string]struct {
		code   int
		answer string
		want   string
	}{
		"stored":     {0, `{"id":"` + defaultSchematic + `"}`, ""},
		"refused":    {curlRefused, `{"error":"bad schematic"}`, ruleRefused},
		"no connect": {7, "", ruleUnanswered},
		"timed out":  {28, "", ruleUnanswered},
		"other ID":   {0, `{"id":"0"}`, ruleOtherID},
		"no JSON":    {0, "<html>", ruleOtherID},
	} {
		found, err := posted(tc.code, "curl: said so\n", tc.answer)
		if err != nil {
			t.Errorf("%s: posted() = %v", name, err)

			continue
		}

		switch {
		case tc.want == "" && len(found) != 0:
			t.Errorf("%s: posted() = %v, want nothing", name, found)
		case tc.want != "" && (len(found) != 1 || found[0].rule != tc.want):
			t.Errorf("%s: posted() = %v, want one by %s", name, found, tc.want)
		}
	}

	if found, err := posted(127, "curl: not found\n", ""); found != nil ||
		err == nil || !strings.Contains(err.Error(), "exited 127: curl: not found") {
		t.Errorf("posted(127) = %v, %v; want why curl could not run", found, err)
	}
}

// A refusal's message carries the factory's answer.
func TestPostedRefusalSaysWhy(t *testing.T) {
	found, _ := posted(curlRefused, "curl: (22) 400\n", `{"error":"bad schematic"}`)
	if len(found) != 1 || !strings.Contains(found[0].message, "bad schematic") {
		t.Errorf("posted(refused) = %v, want the answer in the message", found)
	}
}

// judge records the factory's service as examined and each finding as a result
// at it; with nothing found, the run is clean.
func TestJudge(t *testing.T) {
	clean := outcome.NewRun("image-factory-validate schematic", "v0.0.0")
	judge(clean, nil)

	if got := outcome.Of(clean); got != outcome.Clean {
		t.Errorf("clean outcome = %v, want %v", got, outcome.Clean)
	}

	if len(clean.Artifacts) != 1 || *clean.Artifacts[0].Location.URI != service {
		t.Errorf("artifacts = %v, want the service", clean.Artifacts)
	}

	found := outcome.NewRun("image-factory-validate schematic", "v0.0.0")
	judge(found, []finding{{ruleRefused, "refused"}})

	if got := outcome.Of(found); got != outcome.Findings {
		t.Fatalf("found outcome = %v, want %v", got, outcome.Findings)
	}

	r := found.Results[0]
	if *r.RuleID != ruleRefused || *r.Locations[0].PhysicalLocation.ArtifactLocation.URI != service {
		t.Errorf("result = %s at %s", *r.RuleID, *r.Locations[0].PhysicalLocation.ArtifactLocation.URI)
	}
}
