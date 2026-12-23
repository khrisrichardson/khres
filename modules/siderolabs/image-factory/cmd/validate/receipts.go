// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
)

// Rules of the results Schematic finds.
const (
	// ruleUnanswered is a factory that never answers: it did not start.
	ruleUnanswered = "factory-does-not-answer"
	// ruleRefused is a factory that answers the schematic with an error.
	ruleRefused = "factory-refuses-schematic"
	// ruleOtherID is a factory that answers with another ID, or with what is
	// no schematic's ID: it did not store the schematic as Sidero documents.
	ruleOtherID = "schematic-id-differs"
)

// service is the factory's service, by its DAG link, as Dagger names it: what
// Schematic examines, and where each result is.
const service = "dag://#ImageFactory.service"

// curlRefused is the status curl --fail-with-body exits with when the server
// answers with an HTTP error.
const curlRefused = 22

// curlUnanswered are the statuses curl exits with when no server answers: it
// cannot resolve the host (6) or connect to it (7), the time runs out (28), or
// the server closes the connection without a reply (52) or while sending one
// (56).
var curlUnanswered = []int{6, 7, 28, 52, 56}

// A finding is what Schematic found by rule, with its message.
type finding struct {
	rule, message string
}

// posted returns what a factory's answer to the schematic shows, given the
// status curl exited with, what it printed on stderr, and the answer it wrote:
// nothing when the factory answers with the schematic's documented ID, and a
// finding when it does not answer, refuses, or answers otherwise. A status
// that says neither is why curl could not run.
func posted(code int, stderr, answer string) ([]finding, error) {
	said := strings.TrimSpace(stderr)

	switch {
	case code == curlRefused:
		return []finding{{ruleRefused, "post the schematic: " + said + " " + answer}}, nil
	case slices.Contains(curlUnanswered, code):
		return []finding{{ruleUnanswered, "post the schematic: " + said}}, nil
	case code != 0:
		return nil, fmt.Errorf("curl exited %d: %s", code, said)
	}

	var resp struct {
		ID string `json:"id"`
	}

	if err := json.Unmarshal([]byte(answer), &resp); err != nil {
		return []finding{{
			ruleOtherID,
			fmt.Sprintf("the answer %q is no schematic: %v", answer, err),
		}}, nil
	}

	if resp.ID != defaultSchematic {
		return []finding{{
			ruleOtherID,
			fmt.Sprintf("schematic ID %q, want %q", resp.ID, defaultSchematic),
		}}, nil
	}

	return nil, nil
}

// judge fills run with the factory's service, what Schematic examined, and a
// result for each finding, at the service.
func judge(run *sarif.Run, found []finding) {
	run.Results = []*sarif.Result{}
	outcome.Reported(run, outcome.KindDaggerFunction, service)

	for _, f := range found {
		run.Results = append(run.Results, sarif.NewRuleResult(f.rule).
			WithMessage(sarif.NewTextMessage(f.message)).
			WithLocations([]*sarif.Location{sarif.NewLocationWithPhysicalLocation(
				sarif.NewPhysicalLocation().
					WithArtifactLocation(sarif.NewSimpleArtifactLocation(service)))}))
	}

	run.Invocations[0].WithExecutionSuccessful(true)
}
