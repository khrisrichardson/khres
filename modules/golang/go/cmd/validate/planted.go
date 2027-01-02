// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/directive"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/planted"
	planteddirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/planted/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome/control"

	"dagger/go-validate/internal/dagger"
	gotool "dagger/go-validate/internal/dagger/clients/golang"
)

// The checks that Planted controls, by DAG link.
const (
	constraintsCheck = "dag://#GoValidate.buildConstraints"
	directivesCheck  = "dag://#GoValidate.directives"
	localPathsCheck  = "dag://#GoValidate.localPaths"
	replacesCheck    = "dag://#GoValidate.replaces"
	testCheck        = "dag://#GoValidateGoModule.test"
)

const (
	goMod = "go.mod"
	// plantedPackage is the import path of the planted module, and of its one package.
	plantedPackage = "example.com/planted"
	plantedModule  = "module " + plantedPackage + "\n\n"
	// plantedGoMod requires nothing, so checking its module downloads nothing.
	plantedGoMod = plantedModule + "go 1.24\n"
	// unparsedGoMod is one no check can read.
	unparsedGoMod = "module (\n"
	unparsedInput = "a go.mod that does not parse"

	plantedProgram = "package main\n\nfunc main() {}\n"
	plantedTest    = "planted_test.go"
	windowsFile    = "planted_windows.go"
	windowsBuild   = "windows/amd64"

	replaceInside  = "replace example.com/library => ./library"
	replaceOutside = "replace example.com/library => ../library"
)

// Planted fails when a check of this module misses a planted problem.
//
// It fails too when one reports a planted input with no problem, or passes one it
// cannot judge.
//
// A release of Go that writes what it finds another way could have a check find
// nothing, which reads as Go code with no problem. So this runs each check, on the
// pinned toolchain, over planted Go modules: some it must report, one it must pass,
// and one it cannot read, which must end could not run. They require nothing it would
// download: a private module comes from a directory, and another from a module proxy
// that this starts. It does not read the workspace.
//
// The check changes is not among them: it runs on a planted module itself.
//
// Its receipt examines each check, and finds each control that did not end as it
// must.
// +check
func (*GoValidate) Planted(ctx context.Context) error {
	version, err := gotool.New().Pinned(ctx)

	var controls []control.Control
	if err == nil {
		controls, err = plantedControls(ctx)
	}

	return control.Check(ctx, "go-validate planted", version, err, controls...)
}

// plantedControls returns the controls of each check of this module.
func plantedControls(ctx context.Context) ([]control.Control, error) {
	toolchain, err := toolchainRelease(ctx, gotool.New())
	if err != nil {
		return nil, err
	}

	directives, err := directivesControls(toolchain)
	if err != nil {
		return nil, err
	}

	localPaths, err := localPathsControls()
	if err != nil {
		return nil, err
	}

	private, err := privateControls()
	if err != nil {
		return nil, err
	}

	proxied, err := proxyControls(ctx)
	if err != nil {
		return nil, err
	}

	out := append(testControls(), private...)
	out = append(out, proxied...)
	out = append(out, constraintsControls()...)
	out = append(out, directives...)
	out = append(out, localPaths...)

	return append(out, replacesControls()...), nil
}

// testControls returns the controls of the check of a Go module's tests.
func testControls() []control.Control {
	on := func(contents, body string, everyTest bool) func(context.Context) error {
		test := "package main\n\nimport \"testing\"\n\nfunc TestPlanted(t *testing.T) {" + body + "}\n"
		m := &GoModule{
			Path: ".", EveryTest: everyTest,
			Source: goModule(contents).WithNewFile(plantedTest, test),
		}

		return m.Test
	}

	tagged := &GoModule{
		Path: ".",
		Source: goModule(plantedGoMod).WithNewFile(plantedTest, "//go:build planted\n\n"+
			"package main\n\nimport \"testing\"\n\nfunc TestPlanted(t *testing.T) {}\n"),
	}

	benchmark := &GoModule{
		Path: ".",
		Source: goModule(plantedGoMod).WithNewFile(plantedTest, "package main\n\n"+
			"import \"testing\"\n\nfunc BenchmarkPlanted(b *testing.B) {}\n"),
	}

	return []control.Control{
		{
			Check: testCheck, Input: "a module whose only test is behind a build tag",
			Want: outcome.CouldNotRun, Says: "go test ran nothing", Run: tagged.Test,
		},
		{
			Check: testCheck, Input: "a module whose only test file holds a benchmark",
			Want: outcome.CouldNotRun, Says: "go test ran nothing", Run: benchmark.Test,
		},
		{
			Check: testCheck, Input: "a test that fails",
			Want: outcome.Findings, At: plantedPackage, Says: ruleFailingTest,
			Run: on(plantedGoMod, ` t.Error("planted") `, false),
		},
		{
			Check: testCheck, Input: "a test that does not compile",
			Want: outcome.Findings, At: plantedPackage, Says: ruleBuildFailure,
			Run: on(plantedGoMod, " t.Planted() ", false),
		},
		{
			Check: testCheck, Input: "a test that skips, where every test must run",
			Want: outcome.Findings, At: plantedPackage, Says: ruleSkippedTest,
			Run: on(plantedGoMod, ` t.Skip("planted") `, true),
		},
		{
			Check: testCheck, Input: "a test that passes",
			Want: outcome.Clean, At: plantedPackage, Run: on(plantedGoMod, "", true),
		},
		{
			Check: testCheck, Input: unparsedInput,
			Want: outcome.CouldNotRun, Says: goMod, Run: on(unparsedGoMod, "", false),
		},
	}
}

// constraintsControls returns the controls of the check of build constraints.
func constraintsControls() []control.Control {
	on := func(dir *core.Directory, builds ...string) func(context.Context) error {
		return workspace((&GoValidate{Builds: builds}).BuildConstraints, dir)
	}

	program := goModule(plantedGoMod)
	forWindows := program.WithNewFile(windowsFile,
		"package main\n\nimport \"fmt\"\n\nfunc init() { fmt.Printf(\"%d\\n\", \"planted\") }\n")

	return []control.Control{
		{
			Check: constraintsCheck, Input: "a file for a platform no build is for",
			Want: outcome.Findings, At: windowsFile, Says: ruleUnbuilt, Run: on(forWindows),
		},
		{
			Check: constraintsCheck, Input: "a declared build whose file go vet reports",
			Want: outcome.Findings, At: windowsFile, Says: ruleVet,
			Run: on(forWindows, windowsBuild),
		},
		{
			Check: constraintsCheck, Input: "a declared build that includes no other file",
			Want: outcome.Findings, At: declaration.Config, Says: ruleVainBuild,
			Run: on(program, windowsBuild),
		},
		{
			Check: constraintsCheck, Input: "a file every build includes",
			Want: outcome.Clean, At: programFile, Run: on(program),
		},
		{
			Check: constraintsCheck, Input: unparsedInput,
			Want: outcome.CouldNotRun, Says: goMod, Run: on(goModule(unparsedGoMod)),
		},
	}
}

// directivesControls returns the controls of the check of go directives, for the
// pinned toolchain, whose release a module that is no library must name.
func directivesControls(toolchain string) ([]control.Control, error) {
	const libraryGoMod = "library/" + goMod

	floor, err := directive.Floor(toolchain)
	if err != nil {
		return nil, err
	}

	on := func(library string) func(context.Context) error {
		app := plantedModule + "go " + toolchain +
			"\n\nrequire example.com/library v0.0.0\n\n" + replaceInside + "\n"

		return workspace((&GoValidate{}).Directives, core.NewDirectory().
			WithNewFile(goMod, app).WithNewFile(libraryGoMod, library))
	}

	const (
		library     = "module example.com/library\n\ngo "
		libraryFile = "library.go"
	)

	alone := func(file, contents string) func(context.Context) error {
		return workspace((&GoValidate{}).Directives, core.NewDirectory().
			WithNewFile(goMod, library+floor+"\n").
			WithNewFile(libraryFile, "package library\n").
			WithNewFile(file, contents))
	}

	return []control.Control{
		{
			Check: directivesCheck, Input: "a library that names the newest Go",
			Want: outcome.Findings, At: libraryGoMod, Says: "go-directive-differs",
			Run: on(library + toolchain + "\n"),
		},
		{
			Check: directivesCheck, Input: "a library that names the oldest supported Go",
			Want: outcome.Clean, At: libraryGoMod, Run: on(library + floor + "\n"),
		},
		{
			// No build includes the program, so it makes the module none.
			Check: directivesCheck, Input: "a repository of one library that names the oldest Go",
			Want: outcome.Clean, At: goMod,
			Run: alone("generate.go", "//go:build ignore\n\npackage main\n"),
		},
		{
			Check: directivesCheck, Input: "a repository of one program that names the oldest Go",
			Want: outcome.Findings, At: goMod, Says: "go-directive-differs",
			Run: alone("cmd/planted/main.go", "package main\n"),
		},
		{
			Check: directivesCheck, Input: unparsedInput,
			Want: outcome.CouldNotRun, Says: goMod, Run: on(unparsedGoMod),
		},
	}, nil
}

// localPathsControls returns the controls of the check of the paths a commit builds
// from.
func localPathsControls() ([]control.Control, error) {
	on := func(contents string) (func(context.Context) error, error) {
		repository, _, err := planteddirectory.New(planted.Commit{
			Message: "plant", Files: map[string]string{goMod: contents},
		})

		return workspace((&GoValidate{}).LocalPaths, repository), err
	}

	outside, err := on(plantedModule + replaceOutside + "\n")
	if err != nil {
		return nil, err
	}

	inside, err := on(plantedModule + replaceInside + "\n")
	if err != nil {
		return nil, err
	}

	unparsed, err := on(unparsedGoMod)
	if err != nil {
		return nil, err
	}

	return []control.Control{
		{
			Check: localPathsCheck, Input: "a replace by a directory outside the repository",
			Want: outcome.Findings, At: goMod, Says: "path-outside-repository", Run: outside,
		},
		{
			Check: localPathsCheck, Input: "a replace by a directory of the repository",
			Want: outcome.Clean, At: goMod, Run: inside,
		},
		{
			Check: localPathsCheck, Input: unparsedInput,
			Want: outcome.CouldNotRun, Says: goMod, Run: unparsed,
		},
	}, nil
}

// replacesControls returns the controls of the check of replaces' reasons.
func replacesControls() []control.Control {
	on := func(contents string) func(context.Context) error {
		return workspace((&GoValidate{}).Replaces, goModule(contents))
	}

	return []control.Control{
		{
			Check: replacesCheck, Input: "a replace with no reason",
			Want: outcome.Findings, At: goMod, Says: "replace-gives-no-reason",
			Run: on(plantedModule + replaceInside + "\n"),
		},
		{
			Check: replacesCheck, Input: "a replace with one",
			Want: outcome.Clean, At: goMod,
			Run: on(plantedModule + replaceInside + " // planted\n"),
		},
		{
			Check: replacesCheck, Input: unparsedInput,
			Want: outcome.CouldNotRun, Says: goMod, Run: on(unparsedGoMod),
		},
	}
}

// goModule returns a Go module of one program, whose go.mod holds contents.
func goModule(contents string) *core.Directory {
	return core.NewDirectory().
		WithNewFile(goMod, contents).
		WithNewFile(programFile, plantedProgram)
}

// workspace returns a run of check on the workspace dir is.
func workspace(
	check func(context.Context, *dagger.Workspace) error, dir *core.Directory,
) func(context.Context) error {
	return func(ctx context.Context) error { return check(ctx, dir.AsWorkspace()) }
}
