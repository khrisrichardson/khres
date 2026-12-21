// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"strings"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"
)

// ruleRejected is a template omnictl rejects.
const ruleRejected = "template-rejected"

// rejectedExitCode is the status omnictl exits with when it rejects a
// template.
const rejectedExitCode = 1

// A rejection is a template omnictl rejects, at its path, with what omnictl
// says of it.
type rejection struct {
	path, said string
}

// judge fills run with examined, each template validated, and a result for
// each template omnictl rejects, at its path. omnictl's word on a template is
// whole, so a rejected template is one result.
func judge(run *sarif.Run, examined []string, rejected []rejection) {
	run.Results = []*sarif.Result{}

	for _, e := range examined {
		run.AddDistinctArtifact(e)
	}

	for _, r := range rejected {
		run.Results = append(run.Results, sarif.NewRuleResult(ruleRejected).
			WithMessage(sarif.NewTextMessage(r.said)).
			WithLocations([]*sarif.Location{sarif.NewLocationWithPhysicalLocation(
				sarif.NewPhysicalLocation().
					WithArtifactLocation(sarif.NewSimpleArtifactLocation(r.path)))}))
	}

	run.Invocations[0].WithExecutionSuccessful(true)
}

// verdict returns what omnictl, exiting code with stderr, says of a template,
// whether it rejects it, and why it could not run: it exits 0 for a template
// it accepts and rejectedExitCode for one it rejects, saying why on stderr
// after its "Error: "; any other status could not run.
func verdict(code int, stderr string) (said string, rejects bool, err error) {
	said = strings.TrimPrefix(strings.TrimSpace(stderr), "Error: ")

	switch code {
	case 0:
		return "", false, nil
	case rejectedExitCode:
		return said, true, nil
	}

	return "", false, fmt.Errorf("omnictl exited %d: %s", code, said)
}
