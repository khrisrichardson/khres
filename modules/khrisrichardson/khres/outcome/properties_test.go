// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package outcome_test

import (
	"testing"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
)

// A receipt answers only the nonce it repeats, once it is read back from its
// log, as a caller reads it.
func TestAnswers(t *testing.T) {
	t.Parallel()

	const mine = "mine"

	for name, tt := range map[string]struct {
		given, asked string
		answers      bool
	}{
		"its own":                     {given: mine, asked: mine, answers: true},
		"another run's":               {given: "theirs", asked: mine},
		"none given":                  {asked: mine},
		"none asked for":              {given: mine},
		"neither given nor asked for": {},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			run := outcome.NewRun("tool", "1.0.0")
			outcome.Repeat(run, tt.given)

			log, err := outcome.Log(run)
			if err != nil {
				t.Fatal(err)
			}

			read, err := sarif.FromString(log)
			if err != nil {
				t.Fatal(err)
			}

			if err := outcome.Answers(read.Runs[0], tt.asked); (err == nil) != tt.answers {
				t.Errorf("Answers = %v; want it to answer: %t", err, tt.answers)
			}
		})
	}

	if outcome.Answers(nil, mine) == nil {
		t.Error("no receipt answers a nonce")
	}
}
