// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome/control"

	"dagger/importvet-validate/internal/dagger/clients/importvet"
)

const (
	// importsCheck is the check that Planted controls, by DAG link.
	importsCheck = "dag://#ImportvetValidate.imports"
	plantedFile  = "main.go"
	// plantedModule is the planted module's go.mod. It requires nothing, so checking
	// it downloads nothing.
	plantedModule = "module example.com/planted\n\ngo 1.24\n"
	// plantedProgram imports os, which denied denies and allowed does not.
	plantedProgram = "package main\n\nimport \"os\"\n\nfunc main() { os.Exit(0) }\n"
	denied         = "rules:\n- action: deny\n  regexp: ^os$\n"
	allowed        = "rules:\n- action: deny\n  regexp: ^planted$\n"
	// misspelled is a rule file with a key importvet does not know.
	misspelled = "rule:\n- action: deny\n  regexp: ^os$\n"
)

// Planted fails when a check of this module misses a planted problem.
//
// It fails too when one reports a planted input with no problem, or passes one it
// cannot judge.
//
// A release of importvet that writes what it finds another way could have the check
// find nothing, which reads as imports with no problem. So this runs the check, on the
// pinned importvet, over a planted program: under a rule that denies what it imports,
// one that does not, and a rule file importvet does not know, which must end could not
// run. It does not read the workspace, so it says nothing of the rules the workspace's
// own files have.
//
// Its receipt examines each check, and finds each control that did not end as it
// must.
// +check
func (v *ImportvetValidate) Planted(ctx context.Context) error {
	version, err := importvet.New().Pinned(ctx)

	return control.Check(ctx, "importvet-validate planted", version, err, v.controls()...)
}

// controls returns the controls of each check of this module.
func (v *ImportvetValidate) controls() []control.Control {
	under := func(rules string) func(context.Context) error {
		return func(ctx context.Context) error {
			return v.Imports(ctx, core.NewDirectory().
				WithNewFile("go.mod", plantedModule).
				WithNewFile(plantedFile, plantedProgram).
				WithNewFile(config, rules).
				AsWorkspace())
		}
	}

	return []control.Control{
		{
			Check: importsCheck, Input: "an import a rule denies",
			Want: outcome.Findings, At: plantedFile, Says: "denied-import", Run: under(denied),
		},
		{
			Check: importsCheck, Input: "an import no rule denies",
			Want: outcome.Clean, At: config, Run: under(allowed),
		},
		{
			Check: importsCheck, Input: "a rule file with a misspelled key",
			Want: outcome.CouldNotRun, Says: "does not know the configuration",
			Run: under(misspelled),
		},
	}
}
