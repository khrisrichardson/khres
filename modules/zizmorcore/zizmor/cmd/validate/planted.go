// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome/control"

	"dagger/zizmor-validate/internal/dagger/clients/zizmor"
)

const (
	// auditCheck is the check that Planted controls, by DAG link.
	auditCheck = "dag://#ZizmorValidate.audit"
	// plantedWorkflow is where the planted workflow is.
	plantedWorkflow = ".github/workflows/planted.yaml"
	// workflowHead starts a workflow, up to the script of its one step.
	workflowHead = "on: issues\npermissions: {}\njobs:\n  planted:\n" +
		"    runs-on: ubuntu-latest\n    steps:\n      - run: "
)

// Planted fails when a check of this module misses a planted problem.
//
// It fails too when one reports a planted input with no problem, or passes one it
// cannot judge.
//
// A release of zizmor that writes its report another way could have the check find
// nothing, which reads as workflows with no problem.
// So this runs each check, on the pinned zizmor, over workspaces of planted files:
// one it must report, one it must pass, and one that must end could not run. It does
// not read the workspace, so it says nothing of what the
// workspace's own zizmor.yml turns off.
//
// Its receipt examines each check, and finds each control that did not end as it
// must.
// +check
func (v *ZizmorValidate) Planted(ctx context.Context) error {
	version, err := zizmor.New().Pinned(ctx)

	return control.Check(ctx, "zizmor-validate planted", version, err, v.controls()...)
}

// controls returns the controls of each check of this module.
func (v *ZizmorValidate) controls() []control.Control {
	on := func(contents string) func(context.Context) error {
		return func(ctx context.Context) error {
			return v.Audit(ctx,
				core.NewDirectory().WithNewFile(plantedWorkflow, contents).AsWorkspace())
		}
	}

	return []control.Control{
		{
			Check: auditCheck, Input: "a script an outsider's text is written into",
			Want: outcome.Findings, At: plantedWorkflow, Says: "template-injection",
			Run: on(workflowHead + "echo ${{ github.event.issue.title }}\n"),
		},
		{
			Check: auditCheck, Input: "a script of its own text",
			Want: outcome.Clean, At: plantedWorkflow, Run: on(workflowHead + "echo planted\n"),
		},
		{
			Check: auditCheck, Input: "a workflow that does not parse",
			Want: outcome.CouldNotRun, Says: plantedWorkflow, Run: on("on: [\n"),
		},
	}
}
