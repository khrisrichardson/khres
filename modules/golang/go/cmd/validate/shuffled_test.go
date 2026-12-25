// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strconv"
	"strings"
	"testing"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"
)

// One source always gives one seed, another gives another, and go test takes each.
func TestSeed(t *testing.T) {
	t.Parallel()

	first := seed("sha256:a")
	if again := seed("sha256:a"); again != first {
		t.Errorf("seed = %s, then %s; want one for one source", first, again)
	}

	if other := seed("sha256:b"); other == first {
		t.Errorf("seed = %s for two sources; want two", first)
	}

	if _, err := strconv.ParseInt(first, 10, 64); err != nil {
		t.Errorf("seed = %s, want what go test -shuffle takes: %v", first, err)
	}
}

// What the order can decide says how to run it again; a build that failed does not.
func TestRepeatable(t *testing.T) {
	t.Parallel()

	for rule, want := range map[string]bool{
		ruleFailingTest: true, rulePackageFailure: true, ruleBuildFailure: false,
	} {
		r := result(rule, examplePackage, exampleTest, nil)
		repeatable([]*sarif.Result{r}, "7")

		if got := strings.HasSuffix(*r.Message.Text, shuffleFlag+"7"); got != want {
			t.Errorf("%s says %q; want the seed: %v", rule, *r.Message.Text, want)
		}
	}
}
