// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome/control"

	golicenses "dagger/go-licenses-validate/internal/dagger/clients/go-licenses"
)

// licensesCheck is the check that Planted controls, by DAG link.
const licensesCheck = "dag://#GoLicensesValidateGoModule.licenses"

const (
	// dependency is the module the planted one builds with, a small one with no
	// dependency of its own, and dependencyLicense its license. go.sum holds its
	// content, so its version never needs to move.
	dependency        = "github.com/pkg/errors"
	dependencyLicense = "BSD-2-Clause"
	// plantedGoMod and plantedGoSum are the planted module's own files.
	plantedGoMod = "module example.com/planted\n\ngo 1.24\n\nrequire " + dependency + " v0.9.1\n"
	plantedGoSum = dependency + " v0.9.1 h1:FEBLx1zS214owpjy7qsBeixbURkuhQAwrK5UwLGTwt4=\n" +
		dependency + " v0.9.1/go.mod h1:bwawxfHBFNV+L2hUp1rHADufV3IMtnDRdf1r5NINEl0=\n"
	plantedProgram = "package main\n\nimport \"" + dependency + "\"\n\n" +
		"func main() {\n\tprintln(errors.New(\"planted\").Error())\n}\n"
)

// Planted fails when a check of this module misses a planted problem.
//
// It fails too when one reports a planted input with no problem, or passes one it
// cannot judge.
//
// A release of go-licenses that prints what it finds another way could have the
// check find nothing, which reads as dependencies whose licenses are all allowed.
// So this runs it, on the pinned go-licenses, over a planted Go module with one
// dependency: once with its license not allowed, once with it allowed, and once
// with no license allowed, which must end could not run. It does not read the
// workspace or the allowed setting.
//
// Its receipt examines each check, and finds each control that did not end as it
// must.
// +check
func (*GoLicensesValidate) Planted(ctx context.Context) error {
	version, err := golicenses.New().Pinned(ctx)

	return control.Check(ctx, "go-licenses-validate planted", version, err, controls()...)
}

// controls returns the controls of each check of this module.
func controls() []control.Control {
	return []control.Control{
		{
			Check: licensesCheck, Input: "a dependency whose license is not allowed",
			Want: outcome.Findings, At: "go.mod", Says: refusedRule,
			Run: allowing("MIT"),
		},
		{
			Check: licensesCheck, Input: "a dependency whose license is allowed",
			Want: outcome.Clean, At: dependency,
			Run: allowing(dependencyLicense),
		},
		{
			Check: licensesCheck, Input: "a dependency, with no license allowed",
			Want: outcome.CouldNotRun, Says: errNoneAllowed.Error(),
			Run: allowing(),
		},
	}
}

// allowing returns a run of Licenses on the planted module that allows licenses.
func allowing(licenses ...string) func(context.Context) error {
	return func(ctx context.Context) error {
		modules, err := (&GoLicensesValidate{Allowed: licenses}).Modules(ctx, core.NewDirectory().
			WithNewFile("go.mod", plantedGoMod).
			WithNewFile("go.sum", plantedGoSum).
			WithNewFile("main.go", plantedProgram).
			AsWorkspace())
		if err != nil {
			return err
		}

		module, err := modules.Module(ctx, ".")
		if err != nil {
			return err
		}

		return module.Licenses(ctx)
	}
}
