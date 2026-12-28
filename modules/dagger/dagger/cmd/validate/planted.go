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
)

// The checks that Planted controls, by DAG link.
const (
	emptyDirectoriesCheck = "dag://#DaggerValidate.emptyDirectories"
	flagsCheck            = "dag://#DaggerValidate.flags"
	skipsCheck            = "dag://#DaggerValidate.skips"
)

const (
	// plantedModule is the name of the planted module, and its directory.
	plantedModule = "planted"
	// plantedConfig is the dagger.toml of a workspace of that module.
	plantedConfig = "[modules.planted]\nsource = \"planted\"\n"
	// plantedManifest is the module's own file. Its entrypoint is one Dagger
	// interprets, so loading the module builds and downloads nothing.
	plantedManifest = "name = \"planted\"\n\n[entrypoint]\nkind = \"dang\"\nsource = \".\"\n"
	// unloadable is an entrypoint that declares no module.
	unloadable = "type Planted {}\n"
	// unloaded is the input of a check that reads that entrypoint.
	unloaded = "a module that does not load"
)

// Planted fails when a check of this module misses a planted problem.
//
// It fails too when one reports a planted input with no problem, or passes one it
// cannot judge.
//
// A release of Dagger that lists a directory's paths, a module's arguments or
// the configuration another way could have a check find nothing, which reads as a
// workspace with no problem. So this runs each check, on the Dagger that runs it,
// over planted workspaces: one it must report, one it must pass, and one that must
// end could not run. It does not read the workspace.
//
// Its receipt examines each check, and finds each control that did not end as it
// must.
// +check
func (v *DaggerValidate) Planted(ctx context.Context) error {
	version, err := module.Version(ctx)

	return control.Check(ctx, "dagger-validate planted", version, err, v.controls()...)
}

// controls returns the controls of each check of this module.
func (v *DaggerValidate) controls() []control.Control {
	const file = plantedModule + "/file"

	skipping := func(function string) *core.Workspace {
		return workspace(plantedConfig+"check.skip = [\""+function+"\"]\n", entrypoint("name"))
	}

	return []control.Control{
		{
			Check: emptyDirectoriesCheck, Input: "an empty directory",
			Want: outcome.Findings, At: plantedModule, Says: "empty-directory",
			Run: on(v.EmptyDirectories,
				core.NewDirectory().WithNewDirectory(plantedModule).AsWorkspace()),
		},
		{
			Check: emptyDirectoriesCheck, Input: "a directory with a file",
			Want: outcome.Clean, At: plantedModule,
			Run: on(v.EmptyDirectories, core.NewDirectory().WithNewFile(file, "").AsWorkspace()),
		},
		{
			Check: emptyDirectoriesCheck, Input: "a workspace with no directory",
			Want: outcome.CouldNotRun, Says: "it examined nothing",
			Run: on(v.EmptyDirectories, core.NewDirectory().AsWorkspace()),
		},
		{
			Check: flagsCheck, Input: "an argument named output",
			Want: outcome.Findings, At: plantedModule, Says: "flag-taken",
			Run: on(v.Flags, workspace(plantedConfig, entrypoint("output"))),
		},
		{
			Check: flagsCheck, Input: "an argument named name",
			Want: outcome.Clean, At: plantedModule,
			Run: on(v.Flags, workspace(plantedConfig, entrypoint("name"))),
		},
		{
			Check: flagsCheck, Input: unloaded,
			Want: outcome.CouldNotRun, Says: "read the interface of " + plantedModule,
			Run: on(v.Flags, workspace(plantedConfig, unloadable)),
		},
		{
			Check: skipsCheck, Input: "a skip of a function the module lacks",
			Want: outcome.Findings, At: declaration.Config, Says: "skip-names-no-function",
			Run: on(v.Skips, skipping("absent")),
		},
		{
			Check: skipsCheck, Input: "a skip of a function the module has",
			Want: outcome.Clean, At: declaration.Config,
			Run: on(v.Skips, skipping("greet")),
		},
		{
			Check: skipsCheck, Input: unloaded,
			Want: outcome.CouldNotRun, Says: "read the functions of " + plantedModule,
			Run: on(v.Skips, workspace(plantedConfig+"check.skip = [\"greet\"]\n", unloadable)),
		},
	}
}

// on returns a run of check on ws.
func on(
	check func(context.Context, *core.Workspace) error, ws *core.Workspace,
) func(context.Context) error {
	return func(ctx context.Context) error { return check(ctx, ws) }
}

// workspace returns a workspace whose dagger.toml is configuration, with the
// planted module, whose entrypoint is source.
func workspace(configuration, source string) *core.Workspace {
	return core.NewDirectory().
		WithNewFile(declaration.Config, configuration).
		WithNewFile(plantedModule+"/dagger-module.toml", plantedManifest).
		WithNewFile(plantedModule+"/main.dang", source).
		AsWorkspace()
}

// entrypoint returns the entrypoint of a module with one function, greet, which
// takes one argument, named argument. Nothing calls it, but Dagger loads no
// entrypoint that has no call.
func entrypoint(argument string) string {
	return `type Entrypoint implements ModuleEntrypoint {
  pub types(workspace: Workspace!): [TypeDef!]! {
    [
      typeDef.withObject("Planted").withFunction(
        function("greet", typeDef.withKind(TypeDefKind.STRING_KIND))
          .withArg("` + argument + `", typeDef.withKind(TypeDefKind.STRING_KIND))
      )
    ]
  }

  pub call(
    workspace: Workspace!, receiverType: String!, receiverValue: JSON, fnName: String!,
    fnArgs: JSON!,
  ): JSON! {
    JSON.encode("") :: JSON!
  }
}
`
}
