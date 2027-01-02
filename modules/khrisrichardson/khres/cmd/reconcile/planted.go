// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"reflect"
	"slices"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome/control"

	"dagger/reconcile/internal/dagger"
)

// What Planted controls, by DAG link: the module's checks, and reconciled, which is a
// function CI calls.
const (
	conflictsCheck = "dag://#Reconcile.conflicts"
	marksCheck     = "dag://#Reconcile.marks"
	pathsCheck     = "dag://#Reconcile.paths"
	skipsCheck     = "dag://#Reconcile.skips"
	reconciledCall = "dag://#Reconcile.reconciled"
)

// plantedFiles is what Planted reads: the workspace's configuration, for the SDK it
// records.
var plantedFiles = declaration.Files{Inputs: []string{declaration.Config}}

// Planted fails when a check of what modules declare misses a planted problem.
//
// It fails too when one reports a planted input with no problem, or passes one it
// cannot judge.
//
// A release of Dagger that lists a workspace's functions another way could have a check
// find none, which reads as modules with no problem. So this runs the checks of
// conflicts, marks, paths and skips on planted workspaces, each with a small module: one each
// must report, one it must pass, and one that must end could not run.
//
// It runs a reconcile, too, on planted Go modules, whose code the SDK the workspace's
// dagger.toml records generates: after a change to one, the bindings of the module that
// has it as a client must be found out of date, and code that no change reaches only by
// a reconcile of everything. An SDK that recorded clients or directories another way
// could have a reconcile leave out what a change reaches, which reads as code that is up
// to date. A workspace that records no such SDK has no such code, and this leaves it out.
//
// And it runs one on two planted generators: one that adds a line to its file each time it
// runs must fail it, and one that writes its file once must not.
//
// Its receipt examines each of those checks, and finds each control that did not end as
// it must.
// +check
//
//nolint:daggercontrol // it plants its inputs, and reads the workspace for the SDK to run
func (r *Reconcile) Planted(ctx context.Context, ws *dagger.Workspace) error {
	version, err := module.Version(ctx)

	config, readErr := plantedFiles.Source(ws).File(declaration.Config).Contents(ctx)

	return control.Check(ctx, "reconcile planted", version, errors.Join(err, readErr),
		slices.Concat(
			conflictsControls(r.Conflicts), marksControls(r.Marks), pathsControls(r.Paths),
			skipsControls(r.Skips), reconciledControls(config), againControls(),
		)...)
}

// workspaceCheck is a check of a workspace.
type workspaceCheck func(context.Context, *dagger.Workspace) error

const (
	// plantedModule is the directory of the planted module, and plantedFile a file of
	// every planted workspace.
	plantedModule = "module"
	plantedFile   = "planted.txt"
	// plantedConfig records the planted module in the workspace.
	plantedConfig = "[modules.planted]\nsource = \"" + plantedModule + "\"\n"
)

// declarationPackage is the import path of the package that a declaration is written with.
var declarationPackage = reflect.TypeFor[declaration.Files]().PkgPath()

// planted is a workspace of one module, planted, written in Dang, so that Dagger loads
// it with nothing to build.
type planted struct {
	// functions are the functions of its main object, in Dang, and files what they
	// declare, in Go, as each module of a workspace declares them.
	functions, files string
	// skips are the lines of the workspace's configuration that skip some of them.
	skips string
	// more are other files, by their paths.
	more map[string]string
}

// on returns a run of check on p.
func (check workspaceCheck) on(p planted) func(context.Context) error {
	dir := p.directory()

	return func(ctx context.Context) error { return check(ctx, dir.AsWorkspace()) }
}

// directory returns the files of p.
func (p planted) directory() *core.Directory {
	dir := core.NewDirectory().
		WithNewFile(plantedFile, "").
		WithNewFile(declaration.Config, plantedConfig+p.skips).
		WithNewFile(plantedModule+"/dagger-module.toml",
			"name = \"planted\"\nengineVersion = \"v1.0.0\"\n\n[runtime]\nsource = \"dang\"\n").
		WithNewFile(plantedModule+"/main.dang", "type Planted {\n"+p.functions+"}\n").
		WithNewFile(plantedModule+"/files.go", "package main\n\nimport \""+declarationPackage+
			"\"\n\n"+p.files)
	for name, contents := range p.more {
		dir = dir.WithNewFile(name, contents)
	}

	return dir
}

// plantedCheck is the name of a planted check, and checkRead its function in Dang.
const (
	plantedCheck = "read"
	checkRead    = "  pub " + plantedCheck + ": Void @check { null }\n"
)

// generatorNamed returns a function in Dang that is a generator.
func generatorNamed(name string) string {
	return "  pub " + name + "(source: Directory! @defaultPath(path: \".\")): Changeset! " +
		"@generate { source.changes(source) }\n"
}

// reads returns the declaration in Go of the planted check, which reads path.
func reads(path string) string {
	return "var " + plantedCheck + "Files = declaration.Files{Inputs: []string{\"" + path + "\"}}\n"
}

// writes returns the declaration in Go of a generator that writes path whole.
func writes(name, path string) string {
	return "var " + name + "Files = declaration.Files{Outputs: []declaration.Output{{" +
		"Kind: declaration.Exclusive, Paths: []string{\"" + path + "\"}}}}\n"
}

// stated returns a file of data that states a generator that writes path whole.
func stated(name, path string) string { return "functions:\n" + written(name, path) }

// written returns what a file of data says of a generator that writes path whole.
func written(name, path string) string {
	return "  " + name + ":\n    inputs: []\n    outputs:\n    - paths: [" + path + "]\n"
}

// conflictsControls returns the controls of check, which reads what generators own.
func conflictsControls(check workspaceCheck) []control.Control {
	const other = "other.txt"

	two := generatorNamed("first") + generatorNamed("second")
	more := map[string]string{other: ""}

	return []control.Control{
		{
			Check: conflictsCheck, Input: "two generators that write one file",
			Want: outcome.Findings, At: plantedFile, Says: "claims-conflict",
			Run: check.on(planted{
				functions: two,
				files:     writes("first", plantedFile) + writes("second", plantedFile),
			}),
		},
		{
			Check: conflictsCheck, Input: "two generators that write a file each",
			Want: outcome.Clean, At: plantedFile,
			Run: check.on(planted{
				functions: two, more: more,
				files: writes("first", plantedFile) + writes("second", other),
			}),
		},
		{
			Check: conflictsCheck, Input: "a generator that writes no file there is",
			Want: outcome.Clean, At: declaration.Config,
			Run: check.on(planted{
				functions: generatorNamed("first"), files: writes("first", "*.none"),
			}),
		},
		{
			Check: conflictsCheck, Input: "a generator that declares nothing",
			Want: outcome.CouldNotRun, Says: "declare no Files",
			Run: check.on(planted{functions: two, files: writes("first", plantedFile)}),
		},
		{
			Check: conflictsCheck, Input: "two generators stated as data that write one file",
			Want: outcome.Findings, At: plantedFile, Says: "claims-conflict",
			Run: check.on(planted{functions: two, more: map[string]string{
				plantedModule + "/" + declaration.DataFile: stated("first", plantedFile) +
					written("second", plantedFile),
			}}),
		},
		{
			Check: conflictsCheck, Input: "a generator stated beside its module, and one by the workspace",
			Want: outcome.Clean, At: plantedFile,
			Run: check.on(planted{functions: two, more: map[string]string{
				other: "",
				plantedModule + "/" + declaration.DataFile: stated("first", plantedFile),
				declaration.DataFile:                       stated("planted/second", other),
			}}),
		},
	}
}

// marksControls returns the controls of check, which reads the files a workspace marks
// generated.
func marksControls(check workspaceCheck) []control.Control {
	generator := generatorNamed("first")
	marked := map[string]string{declaration.Attributes: plantedFile + " linguist-generated\n"}

	return []control.Control{
		{
			Check: marksCheck, Input: "a mark on a file that no generator writes",
			Want: outcome.Findings, At: plantedFile, Says: "marked-by-hand",
			Run: check.on(planted{
				functions: generator, files: writes("first", "other.txt"), more: marked,
			}),
		},
		{
			Check: marksCheck, Input: "a mark on a file that a generator writes",
			Want: outcome.Clean, At: plantedFile,
			Run: check.on(planted{
				functions: generator, files: writes("first", plantedFile), more: marked,
			}),
		},
		{
			Check: marksCheck, Input: "a mark that says what else writes the file",
			Want: outcome.Clean, At: plantedFile,
			Run: check.on(planted{
				functions: generator, files: writes("first", "other.txt"),
				more: map[string]string{declaration.Attributes: "# written by hand: a control\n" +
					plantedFile + " linguist-generated\n"},
			}),
		},
		{
			Check: marksCheck, Input: "a mark beside a generator that declares nothing",
			Want: outcome.Findings, At: plantedFile, Says: "marked-by-hand",
			Run: check.on(planted{functions: generator, more: marked}),
		},
		{
			Check: marksCheck, Input: "a module that does not load",
			Want: outcome.CouldNotRun, Says: "failed to load",
			Run: check.on(planted{functions: "  pub {\n", more: marked}),
		},
	}
}

// pathsControls returns the controls of check, which reads the paths modules name.
func pathsControls(check workspaceCheck) []control.Control {
	const (
		gone = "gone.txt"
		data = plantedModule + "/" + declaration.DataFile
	)

	// given returns the planted check with an argument that is the directory at path by default,
	// of which it ignores all but the planted file when that is the workspace's root.
	given := func(path string) string {
		ignored := ""
		if path == "/" {
			ignored = " @ignorePatterns(patterns: [\"**\", \"!" + plantedFile + "\"])"
		}

		return "  pub " + plantedCheck + "(source: Directory! @defaultPath(path: \"" + path + "\")" +
			ignored + "): Void @check { null }\n"
	}

	return []control.Control{
		{
			Check: pathsCheck, Input: "a check that reads a file that is not there",
			Want: outcome.Findings, At: gone, Says: "path-not-there",
			Run: check.on(planted{functions: checkRead, files: reads(gone)}),
		},
		{
			Check: pathsCheck, Input: "a check that reads a file that is there",
			Want: outcome.Clean, At: plantedFile,
			Run: check.on(planted{functions: checkRead, files: reads(plantedFile)}),
		},
		{
			Check: pathsCheck, Input: "a check that names no one file",
			Want: outcome.Clean, At: declaration.Config,
			Run: check.on(planted{functions: checkRead, files: reads("*.txt")}),
		},
		{
			Check: pathsCheck, Input: "a name in a file of data that is no function's",
			Want: outcome.Findings, At: data, Says: "function-not-there",
			Run: check.on(planted{
				functions: checkRead, files: reads(plantedFile),
				more: map[string]string{data: stated("reads", plantedFile)},
			}),
		},
		{
			Check: pathsCheck, Input: "a check whose declaration leaves out a file it is given",
			Want: outcome.Findings, At: plantedModule + "/main.dang", Says: "input-left-out",
			Run: check.on(planted{functions: given("."), more: map[string]string{
				data: "functions:\n  " + plantedCheck + ":\n    inputs: [" + plantedModule +
					"/*.toml, " + plantedModule + "/*.go, " + data + "]\n",
			}}),
		},
		{
			Check: pathsCheck, Input: "a check whose argument ignores what its declaration leaves out",
			Want: outcome.Clean, At: plantedFile,
			Run: check.on(planted{functions: given("/"), files: reads(plantedFile)}),
		},
		{
			Check: pathsCheck, Input: "a module that does not load",
			Want: outcome.CouldNotRun, Says: "failed to load",
			Run: check.on(planted{functions: "  pub {\n", files: reads(plantedFile)}),
		},
	}
}

// skipsControls returns the controls of check, which reads the functions a workspace
// skips.
func skipsControls(check workspaceCheck) []control.Control {
	const skip = "check.skip = [\"" + plantedCheck + "\"]\n"

	skipped := planted{functions: checkRead, files: reads("omni:templates"), skips: skip}

	found := skipped
	found.more = map[string]string{"cluster.yaml": "kind: Cluster\nname: planted\n"}

	unnamed := skipped
	unnamed.skips = "check.skip = [\"planted\"]\n"

	return []control.Control{
		{
			Check: skipsCheck, Input: "a skip of a check that has something to read",
			Want: outcome.Findings, At: declaration.Config, Says: "skip-would-run",
			Run: check.on(found),
		},
		{
			Check: skipsCheck, Input: "a skip of a check that has nothing to read",
			Want: outcome.Clean, At: declaration.Config, Run: check.on(skipped),
		},
		{
			Check: skipsCheck, Input: "a skip that names no function",
			Want: outcome.CouldNotRun, Says: "names no function", Run: check.on(unnamed),
		},
	}
}
