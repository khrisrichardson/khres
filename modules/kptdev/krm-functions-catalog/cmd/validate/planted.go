// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"slices"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome/control"

	"dagger/krm-functions-catalog-validate/internal/dagger"
)

// The checks that Planted controls, by DAG link.
const (
	keysCheck    = "dag://#KrmFunctionsCatalogValidate.keys"
	settersCheck = "dag://#KrmFunctionsCatalogValidate.setters"
	valuesCheck  = "dag://#KrmFunctionsCatalogValidate.values"
)

const (
	plantedFile = "planted.yaml"
	// setter names a source, and mirrored is the key that says so.
	setter   = " # kpt-set: ${https://github.com/planted/planted.git}\n"
	mirrored = "GITHUB_COM_PLANTED_PLANTED_GIT: "
	// good is a pin with nothing wrong.
	good = mirrored + "v1.0.0" + setter
	// missing is a directory that is not there, which no check can read.
	missing = "missing"
)

// Planted fails when a check of this module misses a planted problem.
//
// It fails too when one reports a planted input with no problem, or passes one it
// cannot judge.
//
// A check that reads no setter reads as a workspace whose setters are all right. So
// this runs each check over workspaces of planted pins: some it must report, one it
// must pass, and one it cannot read, which must end could not run. It does not read
// the workspace.
//
// Its receipt examines each check, and finds each control that did not end as it
// must.
// +check
func (v *KrmFunctionsCatalogValidate) Planted(ctx context.Context) error {
	version, err := module.Version(ctx)

	return control.Check(ctx, "krm-functions-catalog-validate planted", version, err,
		v.controls()...)
}

// controls returns the controls of each check of this module.
func (v *KrmFunctionsCatalogValidate) controls() []control.Control {
	findings := []control.Control{
		{
			Check: keysCheck, Input: "a key that does not mirror its setter",
			Want: outcome.Findings, At: plantedFile, Says: "key-mirrors-no-setter",
			Run: on(v.Keys, "PLANTED: v1.0.0"+setter),
		},
		{
			Check: settersCheck, Input: "a setter that names no source",
			Want: outcome.Findings, At: plantedFile, Says: "setter-names-no-source",
			Run: on(v.Setters, "PLANTED: v1.0.0 # kpt-set: ${planted}\n"),
		},
		{
			Check: settersCheck, Input: "a setter of a policy that is not there",
			Want: outcome.Findings, At: plantedFile, Says: "setter-names-no-policy",
			Run: on(v.Setters,
				"PLANTED: v1.0.0 # kpt-set: ${https://github.com/planted/planted.git?next}\n"),
		},
		{
			Check: valuesCheck, Input: "two values of one setter",
			Want: outcome.Findings, At: plantedFile, Says: "setter-writes-values",
			Run: on(v.Values, "one:\n  "+good+"two:\n  "+mirrored+"v2.0.0"+setter),
		},
	}

	return slices.Concat(findings,
		others(keysCheck, v.Keys), others(settersCheck, v.Setters), others(valuesCheck, v.Values))
}

// others returns the controls of check that it must pass, and that must end could not
// run, which run runs.
func others(check string, run func(context.Context, *dagger.Workspace) error) []control.Control {
	return []control.Control{
		{
			Check: check, Input: "a pin with nothing wrong",
			Want: outcome.Clean, At: plantedFile, Run: on(run, good),
		},
		{
			Check: check, Input: "a workspace that is not there",
			Want: outcome.CouldNotRun, Says: missing,
			Run: func(ctx context.Context) error {
				return run(ctx, core.NewDirectory().Directory(missing).AsWorkspace())
			},
		},
	}
}

// on returns a run of check on a workspace whose one file holds contents.
func on(
	check func(context.Context, *dagger.Workspace) error, contents string,
) func(context.Context) error {
	return func(ctx context.Context) error {
		return check(ctx, core.NewDirectory().WithNewFile(plantedFile, contents).AsWorkspace())
	}
}
