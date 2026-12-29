// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"slices"
	"strings"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome/control"
	"github.com/khrisrichardson/khres/pkg/project"

	"dagger/validate/internal/dagger"
	"dagger/validate/leaks"
)

// The checks that Planted controls, by DAG link.
const (
	pinsCheck           = "dag://#Validate.pins"
	updatePolicyCheck   = "dag://#Validate.updatePolicy"
	layoutCheck         = "dag://#Validate.layout"
	goroutineLeaksCheck = "dag://#Validate.goroutineLeaks"
)

// Planted fails when a check of this repository's own files misses a planted problem.
//
// It fails too when one reports a planted input with no problem, or passes one it
// cannot judge.
//
// A check whose pattern no longer matches what it looks for finds nothing, which
// reads as files with no problem. So this runs each check that reads files alone, on
// planted ones: some it must report, one it must pass, and one that must end could
// not run. It does not read the workspace.
//
// Its receipt examines each of those checks, and finds each control that did not end
// as it must.
// +check
func (v *Validate) Planted(ctx context.Context) error {
	version, err := module.Version(ctx)

	return control.Check(ctx, "validate planted", version, err, slices.Concat(
		pinsControls(v.Pins), updatePolicyControls(v.UpdatePolicy),
		layoutControls(v.Layout), goroutineLeaksControls(v.GoroutineLeaks),
		toolModulesGeneratedControls(v.ToolModulesGenerated), frameworksControls(v.Frameworks),
	)...)
}

// workspaceCheck is a check of a workspace.
type workspaceCheck func(context.Context, *dagger.Workspace) error

// on returns a run of check on a workspace that holds files, by their paths.
func (check workspaceCheck) on(files map[string]string) func(context.Context) error {
	dir := core.NewDirectory()
	for name, contents := range files {
		dir = dir.WithNewFile(name, contents)
	}

	return func(ctx context.Context) error { return check(ctx, dir.AsWorkspace()) }
}

// plantedPins is a file of pins.
const plantedPins = "env.yaml"

// marked returns a pin of version 1.0.0 whose marker names purl. The marker is in two
// parts here, so that no check of this repository's own pins finds it.
func marked(purl string) string {
	return "PLANTED: 1.0.0 # " + "pin: " + purl + "\n"
}

// plantedModule returns the source of a module at a commit whose object ID is digit
// repeated.
func plantedModule(digit string) string {
	const commitSize = 40

	return "github.com/example/planted@" + strings.Repeat(digit, commitSize)
}

// pinsControls returns the controls of check, which reads pins' markers.
func pinsControls(check workspaceCheck) []control.Control {
	const (
		rule       = "pin-marker"
		digestSize = 64
	)

	// config is a dagger.toml that installs a module at a commit, with marker after it.
	config := func(marker string) *core.Workspace {
		return core.NewDirectory().WithNewFile(declaration.Config,
			"[modules.planted]\nsource = \""+plantedModule("a")+"\""+marker+"\n").AsWorkspace()
	}

	fixed := "image: example.com/planted:1.0.0@sha256:" + strings.Repeat("a", digestSize) + "\n"

	return []control.Control{
		{
			Check: pinsCheck, Input: "a marker that names no package",
			Want: outcome.Findings, At: plantedPins, Says: rule,
			Run: check.on(map[string]string{plantedPins: marked("planted")}),
		},
		{
			Check: pinsCheck, Input: "an image at its digest with no marker",
			Want: outcome.Findings, At: plantedPins, Says: rule,
			Run: check.on(map[string]string{plantedPins: fixed}),
		},
		{
			Check: pinsCheck, Input: "a string with no marker in a file of pins alone",
			Want: outcome.Findings, At: "pinned.go", Says: rule,
			Run: check.on(map[string]string{
				"pinned.go": "package planted\n\nconst planted = \"1.0.0\"\n",
			}),
		},
		{
			Check: pinsCheck, Input: "a pin whose marker names its package",
			Want: outcome.Clean, At: plantedPins,
			Run: check.on(map[string]string{plantedPins: marked("pkg:apk/wolfi/planted")}),
		},
		{
			Check: pinsCheck, Input: "a module at a commit with no marker",
			Want: outcome.Findings, At: declaration.Config, Says: rule,
			Run: func(ctx context.Context) error { return check(ctx, config("")) },
		},
		{
			// Dagger keeps the comment on the line it writes. Without it, the check would
			// report the commit.
			Check: pinsCheck, Input: "a marked module that Dagger moved to another commit",
			Want: outcome.Clean, At: declaration.Config,
			Run: func(ctx context.Context) error {
				return check(ctx, config(" # "+"pin: pkg:github/example/planted").
					WithConfigValue("modules.planted.source", plantedModule("b")))
			},
		},
		{
			Check: pinsCheck, Input: "a workspace with no pin",
			Want: outcome.CouldNotRun, Says: examinedNothing,
			Run: check.on(map[string]string{plantedPins: "planted: true\n"}),
		},
	}
}

// examinedNothing is what a check says that found nothing to judge.
const examinedNothing = "it examined nothing"

// updatePolicyControls returns the controls of check, which reads the update policy.
func updatePolicyControls(check workspaceCheck) []control.Control {
	on := func(rules string) func(context.Context) error {
		return check.on(map[string]string{
			updatePolicyFile: "packageRules:\n" + rules,
			plantedPins:      marked("pkg:apk/wolfi/planted"),
		})
	}

	rule := func(name string) string {
		return "- description: Planted.\n  matchDepNames:\n  - " + name + "\n  allowedVersions: \"*\"\n"
	}

	return []control.Control{
		{
			Check: updatePolicyCheck, Input: "a rule that names no pin",
			Want: outcome.Findings, At: updatePolicyFile, Says: "update-policy",
			Run: on(rule("pkg:apk/wolfi/plantd")),
		},
		{
			Check: updatePolicyCheck, Input: "a rule that names a pin",
			Want: outcome.Clean, At: updatePolicyFile, Run: on(rule("pkg:apk/wolfi/planted")),
		},
		{
			Check: updatePolicyCheck, Input: "a workspace with no policy",
			Want: outcome.CouldNotRun, Says: updatePolicyFile,
			Run: check.on(map[string]string{plantedPins: marked("pkg:apk/wolfi/planted")}),
		},
	}
}

// layoutControls returns the controls of check, which reads each project's README.
func layoutControls(check workspaceCheck) []control.Control {
	// planted is a project with one module, and so with two sections to fill.
	const (
		planted = project.Root + "/planted/planted"
		readme  = planted + "/README.md"
		config  = "[modules.planted]\nsource = \"" + planted + "/cmd/planted\"\n"
		whole   = "<!-- BEGIN modules -->\n<!-- END modules -->\n" +
			"<!-- BEGIN running -->\n<!-- END running -->\n"
	)

	return []control.Control{
		{
			Check: layoutCheck, Input: "a project with no README",
			Want: outcome.Findings, At: planted, Says: "readme-missing",
			Run: check.on(map[string]string{
				declaration.Config: config, planted + "/planted.txt": "",
			}),
		},
		{
			Check: layoutCheck, Input: "a README that lacks a section",
			Want: outcome.Findings, At: readme, Says: "readme-lacks-section",
			Run: check.on(map[string]string{declaration.Config: config, readme: "# Planted\n"}),
		},
		{
			Check: layoutCheck, Input: "a README with every section",
			Want: outcome.Clean, At: planted,
			Run: check.on(map[string]string{declaration.Config: config, readme: whole}),
		},
		{
			Check: layoutCheck, Input: "a workspace with no configuration",
			Want: outcome.CouldNotRun, Says: declaration.Config,
			Run: check.on(map[string]string{readme: whole}),
		},
	}
}

// goroutineLeaksControls returns the controls of check, which reads the tests of
// packages that start goroutines.
func goroutineLeaksControls(check workspaceCheck) []control.Control {
	const (
		planted  = "planted"
		file     = planted + "/planted.go"
		test     = planted + "/planted_test.go"
		starts   = "package planted\n\nfunc start() { go func() {}() }\n"
		verified = "package planted\n\nfunc TestMain(m *testing.M) { goleak.VerifyTestMain(m) }\n"
	)

	return []control.Control{
		{
			Check: goroutineLeaksCheck, Input: "tests that look for no goroutine",
			Want: outcome.Findings, At: planted, Says: leaks.RuleUnchecked,
			Run: check.on(map[string]string{file: starts, test: "package planted\n"}),
		},
		{
			Check: goroutineLeaksCheck, Input: "tests that look for goroutines",
			Want: outcome.Clean, At: planted,
			Run: check.on(map[string]string{file: starts, test: verified}),
		},
		{
			Check: goroutineLeaksCheck, Input: "a file that does not parse",
			Want: outcome.CouldNotRun, Says: file,
			Run: check.on(map[string]string{file: starts + "}\n", test: verified}),
		},
	}
}
