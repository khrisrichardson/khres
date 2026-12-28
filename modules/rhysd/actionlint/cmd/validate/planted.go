// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome/control"
	"github.com/khrisrichardson/khres/modules/koalaman/shellcheck/pkg/directive"

	"dagger/actionlint-validate/internal/dagger/clients/actionlint"
)

// The checks that Planted controls, by DAG link.
const (
	workflowLint         = "dag://#ActionlintValidateWorkflow.lint"
	workflowSuppressions = "dag://#ActionlintValidateWorkflow.suppressions"
	actionLint           = "dag://#ActionlintValidateCompositeAction.lint"
	actionSuppressions   = "dag://#ActionlintValidateCompositeAction.suppressions"
)

const (
	plantedWorkflow = ".github/workflows/planted.yaml"
	plantedAction   = ".github/actions/planted/action.yml"

	// workflowHead and actionHead start a workflow and an action, up to a step.
	workflowHead = "on: push\njobs:\n  planted:\n    runs-on: ubuntu-latest\n    steps:\n"
	actionHead   = "name: planted\ndescription: planted\nruns:\n  using: composite\n  steps:\n"
	// inline is an action whose steps are a flow sequence, which has no line of its
	// own for each step.
	inline = "name: planted\ndescription: planted\n" +
		"runs: {using: composite, steps: [{run: 'true', shell: sh}]}\n"

	// step starts a step that runs a script, whose lines come after it. An action's
	// must name its shell.
	step = "    - shell: sh\n      run: |\n"
	// unquoted has a fault ShellCheck finds, and quoted has none.
	unquoted = "        echo $HOME\n"
	quoted   = "        echo \"$HOME\"\n"
	// reason is a directive that hides the fault of unquoted.
	reason = "        # shellcheck disable=SC2086 # planted\n"
	// noLine is a step whose script has a directive with no line of its own.
	noLine = "    - shell: sh\n" +
		"      run: \"# shellcheck disable=SC2086 # planted\\necho $HOME\\n\"\n"

	// configuration is actionlint's, and unreadable is one it cannot read.
	configuration = ".github/actionlint.yaml"
	unreadable    = "self-hosted-runner: [\n"
)

// Planted fails when a check of this module misses a planted problem.
//
// It fails too when one reports a planted input with no problem, or passes one it
// cannot judge.
//
// A release of actionlint or ShellCheck that writes what it finds another way could
// have a check find nothing, which reads as workflows with no problem.
// So this runs each check, on the pinned actionlint, over workspaces of planted files:
// one it must report, one it must pass, and one that must end could not run. It does
// not read the workspace, so it says nothing of what the
// workspace's own actionlint.yaml ignores.
//
// Its receipt examines each check, and finds each control that did not end as it
// must.
// +check
func (v *ActionlintValidate) Planted(ctx context.Context) error {
	version, err := actionlint.New().Pinned(ctx)

	return control.Check(ctx, "actionlint-validate planted", version, err,
		append(v.workflowControls(), v.actionControls()...)...)
}

// workflowControls returns the controls of each check of a workflow.
func (v *ActionlintValidate) workflowControls() []control.Control {
	return []control.Control{
		{
			Check: workflowLint, Input: "a script with an unquoted variable",
			Want: outcome.Findings, At: plantedWorkflow, Says: shellcheckKind,
			Run: v.onWorkflow((*Workflow).Lint, step+unquoted, ""),
		},
		{
			Check: workflowLint, Input: "a script with a quoted variable",
			Want: outcome.Clean, At: plantedWorkflow,
			Run: v.onWorkflow((*Workflow).Lint, step+quoted, ""),
		},
		{
			Check: workflowLint, Input: "an actionlint.yaml that does not parse",
			Want: outcome.CouldNotRun, Says: configuration,
			Run: v.onWorkflow((*Workflow).Lint, step+quoted, unreadable),
		},
		{
			Check: workflowSuppressions, Input: "a directive that hides nothing",
			Want: outcome.Findings, At: plantedWorkflow, Says: directive.HidesNothing,
			Run: v.onWorkflow((*Workflow).Suppressions, step+reason+quoted, ""),
		},
		{
			Check: workflowSuppressions, Input: "a directive that hides a problem",
			Want: outcome.Clean, At: plantedWorkflow,
			Run: v.onWorkflow((*Workflow).Suppressions, step+reason+unquoted, ""),
		},
		{
			Check: workflowSuppressions, Input: "a directive with no line of its own",
			Want: outcome.CouldNotRun, Says: "quoted or folded script",
			Run: v.onWorkflow((*Workflow).Suppressions, noLine, ""),
		},
	}
}

// actionControls returns the controls of each check of a composite action.
func (v *ActionlintValidate) actionControls() []control.Control {
	return []control.Control{
		{
			Check: actionLint, Input: "a script with an unquoted variable",
			Want: outcome.Findings, At: plantedAction, Says: shellcheckKind,
			Run: v.onAction((*CompositeAction).Lint, actionHead+step+unquoted),
		},
		{
			Check: actionLint, Input: "a script with a quoted variable",
			Want: outcome.Clean, At: plantedAction,
			Run: v.onAction((*CompositeAction).Lint, actionHead+step+quoted),
		},
		{
			Check: actionLint, Input: "steps on one line",
			Want: outcome.CouldNotRun, Says: "not a block sequence",
			Run: v.onAction((*CompositeAction).Lint, inline),
		},
		{
			Check: actionSuppressions, Input: "a directive that hides nothing",
			Want: outcome.Findings, At: plantedAction, Says: directive.HidesNothing,
			Run: v.onAction((*CompositeAction).Suppressions, actionHead+step+reason+quoted),
		},
		{
			Check: actionSuppressions, Input: "a directive that hides a problem",
			Want: outcome.Clean, At: plantedAction,
			Run: v.onAction((*CompositeAction).Suppressions, actionHead+step+reason+unquoted),
		},
		{
			Check: actionSuppressions, Input: "steps on one line",
			Want: outcome.CouldNotRun, Says: "not a block sequence",
			Run: v.onAction((*CompositeAction).Suppressions, inline),
		},
	}
}

// onWorkflow returns a run of check on a workflow of one step, the only one of a
// workspace whose actionlint.yaml, unless it is "", is configured.
func (v *ActionlintValidate) onWorkflow(
	check func(*Workflow, context.Context) error, step, configured string,
) func(context.Context) error {
	dir := core.NewDirectory().WithNewFile(plantedWorkflow, workflowHead+step)
	if configured != "" {
		dir = dir.WithNewFile(configuration, configured)
	}

	return func(ctx context.Context) error {
		workflows, err := v.Workflows(ctx, dir.AsWorkspace())
		if err != nil {
			return err
		}

		workflow, err := workflows.Workflow(ctx, plantedWorkflow)
		if err != nil {
			return err
		}

		return check(workflow, ctx)
	}
}

// onAction returns a run of check on contents, the only action of a workspace.
func (v *ActionlintValidate) onAction(
	check func(*CompositeAction, context.Context) error, contents string,
) func(context.Context) error {
	return func(ctx context.Context) error {
		actions, err := v.CompositeActions(ctx,
			core.NewDirectory().WithNewFile(plantedAction, contents).AsWorkspace())
		if err != nil {
			return err
		}

		action, err := actions.CompositeAction(ctx, plantedAction)
		if err != nil {
			return err
		}

		return check(action, ctx)
	}
}
