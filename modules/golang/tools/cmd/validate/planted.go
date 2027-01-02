// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome/control"

	"dagger/tools-validate/internal/dagger/clients/deadcode"
)

const (
	// unreachableCheck is the check that Planted controls, by DAG link.
	unreachableCheck = "dag://#ToolsValidate.unreachable"
	plantedFile      = "main.go"
	// plantedModule is the planted module's go.mod. It requires nothing, so checking
	// it downloads nothing.
	plantedModule = "module example.com/planted\n\ngo 1.24\n"
	// reached is a program with nothing unreachable, rootless a library that no program
	// or test uses, and unparsed a program that does not parse.
	reached  = "package main\n\nfunc main() {}\n"
	rootless = "package library\n\n// One is one.\nfunc One() int { return 1 }\n"
	unparsed = "package main\n\nfunc main( {}\n"
)

// Planted fails when a check of this module misses a planted problem.
//
// It fails too when one reports a planted input with no problem, or passes one it
// cannot judge.
//
// A release of deadcode that writes what it finds another way could have the check
// find nothing, which reads as code that is all reached. So this runs the check, on
// the pinned deadcode, over planted programs: one with a function that nothing calls,
// one with none, and one that does not parse, which must end could not run. It does
// not read the workspace.
//
// Its receipt examines each check, and finds each control that did not end as it
// must.
// +check
func (v *ToolsValidate) Planted(ctx context.Context) error {
	version, err := deadcode.New().Pinned(ctx)

	return control.Check(ctx, "tools-validate planted", version, err, v.controls()...)
}

// controls returns the controls of each check of this module.
func (v *ToolsValidate) controls() []control.Control {
	on := func(program string) func(context.Context) error {
		return func(ctx context.Context) error {
			return v.Unreachable(ctx, core.NewDirectory().
				WithNewFile("go.mod", plantedModule).
				WithNewFile(plantedFile, program).
				AsWorkspace())
		}
	}

	return []control.Control{
		{
			Check: unreachableCheck, Input: "a function that nothing calls",
			Want: outcome.Findings, At: plantedFile, Says: "unreachable-func",
			Run: on(reached + "\nfunc planted() {}\n"),
		},
		{
			// It examines each Go module, by its directory.
			Check: unreachableCheck, Input: "a program with none",
			Want: outcome.Clean, At: ".", Run: on(reached),
		},
		{
			Check: unreachableCheck, Input: "a library with no program and no test",
			Want: outcome.CouldNotRun, Says: errNoRoot.Error(), Run: on(rootless),
		},
		{
			// The library is not analyzed, and doesn't keep the program from being.
			Check: unreachableCheck, Input: "a function that nothing calls, beside such a library",
			Want: outcome.Findings, At: plantedFile, Says: "unreachable-func",
			Run: func(ctx context.Context) error {
				return v.Unreachable(ctx, core.NewDirectory().
					WithNewFile("go.mod", plantedModule).
					WithNewFile(plantedFile, reached+"\nfunc planted() {}\n").
					WithNewFile("library/go.mod", "module example.com/library\n\ngo 1.26.0\n").
					WithNewFile("library/library.go", rootless).
					AsWorkspace())
			},
		},
		{
			Check: unreachableCheck, Input: "a program that does not parse",
			Want: outcome.CouldNotRun, Says: plantedFile, Run: on(unparsed),
		},
	}
}
