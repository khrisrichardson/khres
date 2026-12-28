// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome/control"

	"dagger/omni-validate/internal/dagger/clients/omnictl"
)

const (
	// templatesCheck is the check that Planted controls, by DAG link.
	templatesCheck = "dag://#OmniValidate.templates"
	plantedFile    = "cluster.yaml"
)

// Planted fails when the check of cluster templates misses a planted problem.
//
// It fails too when the check reports a planted template with no problem, or passes a
// workspace it cannot judge.
//
// A release of omnictl that exits another way for a template it rejects could have the
// check find nothing, which reads as templates with no problem. So this runs the check,
// on the pinned omnictl, over planted templates: one whose Kubernetes version is none,
// one that breaks no rule, and a workspace with none, which must end could not run. It
// does not read the workspace.
//
// Its receipt examines the check, and finds each control that did not end as it must.
// +check
func (v *OmniValidate) Planted(ctx context.Context) error {
	version, err := omnictl.New().Pinned(ctx)

	return control.Check(ctx, "omni-validate planted", version, err, v.controls()...)
}

// controls returns the controls of the check of cluster templates.
func (v *OmniValidate) controls() []control.Control {
	on := func(file, contents string) func(context.Context) error {
		return func(ctx context.Context) error {
			return v.Templates(ctx, core.NewDirectory().WithNewFile(file, contents).AsWorkspace())
		}
	}

	// cluster returns a template of one machine, at the Kubernetes version given.
	cluster := func(kubernetes string) string {
		return "kind: Cluster\nname: planted\nkubernetes:\n  version: " + kubernetes +
			"\ntalos:\n  version: v1.14.7\n---\nkind: ControlPlane\nmachines:\n" +
			"- 00000000-0000-4000-8000-000000000001\n---\nkind: Workers\n"
	}

	return []control.Control{
		{
			Check: templatesCheck, Input: "a template whose Kubernetes version is none",
			Want: outcome.Findings, At: plantedFile, Says: ruleRejected,
			Run: on(plantedFile, cluster("planted")),
		},
		{
			Check: templatesCheck, Input: "a template that breaks no rule",
			Want: outcome.Clean, At: plantedFile, Run: on(plantedFile, cluster("v1.37.3")),
		},
		{
			Check: templatesCheck, Input: "a workspace with no template",
			Want: outcome.CouldNotRun, Says: "omni:templates found nothing",
			Run: on("planted.txt", ""),
		},
	}
}
