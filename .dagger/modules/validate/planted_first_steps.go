// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome/control"

	"dagger/validate/internal/dagger/clients/shfmt"
	"dagger/validate/steps"
)

// firstStepsCheck is what PlantedFirstSteps controls, by DAG link.
const firstStepsCheck = "dag://#Validate.firstSteps"

// The stand-ins for the programs that the steps call, as shell scripts.
const (
	reportsAge = "#!/bin/sh\necho 'asked more than 14 days ago'\nexit 1\n"
	reportsNo  = "#!/bin/sh\n"
)

// PlantedFirstSteps fails when FirstSteps misses a planted fault.
//
// Each fault is a way for a document to leave a repository set up wrongly: a step that fails,
// one that moves no pin, and a check that lets advisories grow old. It fails too when
// FirstSteps reports a document whose steps work, or passes one that shows no step.
//
// Each planted document is a command or none, followed with stand-ins for dagger and git, so
// it says nothing of what the modules do.
//
// Its receipt examines FirstSteps, by its DAG link, and finds each control that did not end
// as it must.
// +check
func (*Validate) PlantedFirstSteps(ctx context.Context) error {
	version, err := module.Version(ctx)

	return control.Check(ctx, "validate planted-first-steps", version, err, firstStepsControls()...)
}

// firstStepsControls returns the controls of FirstSteps.
func firstStepsControls() []control.Control {
	const (
		// moves writes the advisories, and changes each file with a pin.
		moves = "echo '{}' >advisories.json\n" +
			"grep -rlE '# pin: |^require' . | while read -r f; do echo >>\"$f\"; done"
	)

	finds := func(input, rule, dagger, command string) control.Control {
		return control.Control{
			Check: firstStepsCheck, Input: input, Want: outcome.Findings, At: firstSteps, Says: rule,
			Run: ranSteps(dagger, command),
		}
	}

	return []control.Control{
		finds("a step that fails", steps.RuleFails, reportsAge, moves+"\nexit 3"),
		finds("a step that fails before its last command", steps.RuleFails, reportsAge, "false\n"+moves),
		finds("steps that move no pin", steps.RuleIdle, reportsAge, "true"),
		finds("advisories that grow old unseen", steps.RuleUnguarded, reportsNo, moves),
		{
			Check: firstStepsCheck, Input: "steps that work",
			Want: outcome.Clean, At: firstSteps, Run: ranSteps(reportsAge, moves),
		},
		{
			Check: firstStepsCheck, //nolint:daggercontrol // a function that is called, not a check
			Input: "a document that shows no step",
			Want:  outcome.CouldNotRun, Says: steps.ErrNoSteps.Error(), Run: ranSteps(reportsAge, ""),
		},
	}
}

// ranSteps returns a run of FirstSteps on a document that shows command, or nothing when that
// is empty, where dagger is the script in place of the Dagger CLI.
func ranSteps(dagger, command string) func(context.Context) error {
	return func(ctx context.Context) error {
		document := "Nothing.\n"
		if command != "" {
			document = "```" + steps.Shell + "\n" + command + "\n```\n"
		}

		ctr := shfmt.New().Ctr().WithUser("root")
		for name, script := range map[string]string{
			"dagger": dagger, "git": reportsNo, "bash": "#!/bin/sh\nexec sh \"$@\"\n",
		} {
			ctr = ctr.WithNewFile("/usr/local/bin/"+name, script,
				core.ContainerWithNewFileOpts{Permissions: 0o755})
		}

		return judgeSteps(ctx, "", func() (*steps.Followed, error) {
			return follow(ctx, ctr, document, "", "")
		})
	}
}
