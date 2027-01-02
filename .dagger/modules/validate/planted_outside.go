// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome/control"

	"dagger/validate/outside"
)

const (
	// outsideCheck is what PlantedOutside controls, by DAG link.
	outsideCheck = "dag://#Validate.outside"

	// plantedElsewhere is where the workspace holds the planted module, and plantedLock a
	// file of the module's in the repository it is said to come from, where it is at
	// plantedTool.
	plantedElsewhere = "installed"
	plantedLock      = plantedTool + "/lock.json"
)

// The functions of the planted modules, in Dang.
const (
	controlsHold = "  pub planted: Void @check { null }\n"
	controlsMiss = "  pub planted: Void @check { raise \"a control did not end as it must\" }\n"
	judgesNone   = judges + "{ raise \"could not run: it examined nothing\" }\n"
	judgesTidy   = judges + "{ source.file(\"tidy.go\").contents; null }\n"
	asksForLock  = judges + "{ raise \"could not run: stat " + plantedLock + ": no such file\" }\n"

	// judges begins a check that is given the workspace's files, so it plants none.
	judges = "  pub lint(source: Directory! @defaultPath(path: \"/\")): Void @check "
)

// PlantedOutside fails when Outside misses a planted fault.
//
// Each fault is a way for a module to depend on the repository it comes from. It fails too
// when Outside reports a module that works anywhere, or passes a repository with no module
// to run.
//
// Each planted module is a few lines, installed from the workspace itself, so it says
// nothing of whether a module can be fetched from GitHub.
//
// Its receipt examines Outside, by its DAG link, and finds each control that did not end
// as it must.
// +check
func (*Validate) PlantedOutside(ctx context.Context) error {
	version, err := module.Version(ctx)

	return control.Check(ctx, "validate planted-outside", version, err, outsideControls()...)
}

// outsideControls returns the controls of Outside.
func outsideControls() []control.Control {
	finds := func(input, rule, functions string) control.Control {
		return control.Control{
			Check: outsideCheck, Input: input, Want: outcome.Findings, At: plantedTool, Says: rule,
			Run: ranOutside(plantedTool, functions),
		}
	}

	return []control.Control{
		finds("a module that doesn't load", outside.RuleUnloaded, "  pub planted: Nothing! { }\n"),
		finds("a module whose controls fail", outside.RuleControls, controlsMiss),
		finds("a module with a check and no controls", outside.RuleUncontrolled, judgesTidy),
		finds("a check that asks for a file of its repository", outside.RuleNamesPath,
			controlsHold+asksForLock),
		finds("a check that fails where all is in order", outside.RuleRefuses, controlsHold+judgesNone),
		finds("a generator that writes its module's lock", outside.RuleWrites,
			generatorOf("lock", plantedLock)),
		finds("a generator that fails on outdated files", outside.RuleFails,
			"  pub format(source: Directory! @defaultPath(path: \"/\")): Changeset! @generate "+
				"{ raise \"no such module\" }\n"),
		finds("a generator that changes no outdated file", outside.RuleIdle,
			"  pub format(source: Directory! @defaultPath(path: \"/\")): Changeset! @generate "+
				"{ source.changes(source) }\n"),
		finds("a generator that changes what it wrote itself", outside.RuleUnsettled,
			"  pub format(source: Directory! @defaultPath(path: \"/\")): Changeset! @generate "+
				"{ source.withNewFile(path: \"go.mod\", contents: source.file(\"go.mod\").contents "+
				"+ \"// again\\n\").changes(source) }\n"),
		{
			Check: outsideCheck, Input: "a module that works anywhere",
			Want: outcome.Clean, At: plantedTool,
			Run: ranOutside(plantedTool,
				controlsHold+judgesTidy+generatorOf("advisories", "advisories.json")),
		},
		{
			Check: outsideCheck, //nolint:daggercontrol // a function that is called, not a check
			Input: "a repository with no module meant for others",
			Want:  outcome.CouldNotRun, Says: errNoModules.Error(),
			Run: ranOutside(".dagger/modules/planted", controlsHold),
		},
	}
}

// generatorOf returns the function in Dang of a generator called name that writes file.
func generatorOf(name, file string) string {
	return "  pub " + name + "(source: Directory! @defaultPath(path: \"/\")): Changeset! @generate " +
		"{ source.withNewFile(path: \"" + file + "\", contents: \"{}\").changes(source) }\n"
}

// ranOutside returns a run of Outside on a module with functions, which its repository has
// at dir.
func ranOutside(dir, functions string) func(context.Context) error {
	return func(ctx context.Context) error {
		installed := core.NewDirectory().
			WithNewFile("dagger-module.toml",
				"name = \"planted\"\nengineVersion = \"v1.0.0\"\n\n[runtime]\nsource = \"dang\"\n").
			WithNewFile("main.dang", "type Planted {\n"+functions+"}\n")

		_, err := (&elsewhereRun{
			config: core.NewDirectory().
				WithNewFile(declaration.Config, "[modules.planted]\nsource = \""+dir+"\"\n").
				File(declaration.Config),
			files:     core.NewDirectory().WithNewFile(plantedLock, "{}"),
			workspace: core.NewDirectory().WithDirectory(plantedElsewhere, installed),
			outdated:  directoryOf(outside.Outdated()).WithDirectory(plantedElsewhere, installed),
			tidy:      directoryOf(outside.Tidy()).WithDirectory(plantedElsewhere, installed),
			reference: func(string) string { return "./" + plantedElsewhere },
		}).run(ctx)

		return err
	}
}
