// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome/control"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/suppression"

	golangcilint "dagger/golangci-lint-validate/internal/dagger/clients/golangci-lint"
)

// The checks that Planted controls, by DAG link.
const (
	configuredCheck   = "dag://#GolangciLintValidate.configured"
	lintCheck         = "dag://#GolangciLintValidateGoModule.lint"
	suppressionsCheck = "dag://#GolangciLintValidateGoModule.suppressions"
)

const (
	// plantedModule is the import path of the planted Go module, at the root of its
	// workspace, and plantedFile its one Go file.
	plantedModule = "example.com/planted"
	plantedFile   = "main.go"
	// plantedConfig is where the workspace configures golangci-lint.
	plantedConfig = ".golangci.yml"
	// program starts a planted Go file.
	program = "package main\n\nimport \"os\"\n\n"
	// unchecked ignores an error, which errcheck reports, and checked does not.
	unchecked = program + "func main() {\n\tos.Remove(\"planted\")\n}\n"
	checked   = program + "func main() {\n\tif os.Remove(\"planted\") != nil {\n" +
		"\t\tos.Exit(1)\n\t}\n}\n"
	// unsetLinter is a linter that needs no settings, and setLinter one that reports
	// nothing without them.
	unsetLinter = "errcheck"
	setLinter   = "goheader"
	// doublings is how many times slow doubles the work of its program.
	doublings = 22
	// unconfiguredInput is the input of a check with no configuration to read.
	unconfiguredInput = "a workspace with no configuration"
)

// Planted fails when a check of this module misses a planted problem.
//
// It fails too when one reports a planted input with no problem, or passes one it
// cannot judge.
//
// A release of golangci-lint that writes its report or lists its linters another
// way could have a check find nothing, which reads as code with no problem. So
// this runs each check, on the pinned golangci-lint, over planted Go modules: one
// it must report, one it must pass, and one that must end could not run. It does
// not read the workspace, so it says nothing of which linters the workspace's own
// configuration turns on.
//
// Its receipt examines each check, and finds each control that did not end as it
// must.
// +check
func (v *GolangciLintValidate) Planted(ctx context.Context) error {
	version, err := golangcilint.New().Pinned(ctx)

	return control.Check(ctx, "golangci-lint-validate planted", version, err, v.controls()...)
}

// controls returns the controls of each check of this module.
func (v *GolangciLintValidate) controls() []control.Control {
	silenced := func(reason string) *core.Directory {
		return planted(program + "func main() {\n\tos.Remove(\"planted\") //nolint:errcheck // " +
			reason + "\n}\n")
	}

	return []control.Control{
		{
			Check: configuredCheck, Input: "goheader with no template",
			Want: outcome.Findings, At: plantedConfig, Says: ruleNeedsSettings,
			Run: v.onWorkspace(linting(planted(checked), setLinter)),
		},
		{
			Check: configuredCheck, Input: "errcheck, which needs no settings",
			Want: outcome.Clean, At: plantedConfig,
			Run: v.onWorkspace(linting(planted(checked), unsetLinter)),
		},
		{
			Check: configuredCheck, Input: unconfiguredInput,
			Want: outcome.CouldNotRun, Says: "has no golangci-lint configuration",
			Run: v.onWorkspace(planted(checked)),
		},
		{
			Check: lintCheck, Input: "an error that is not checked",
			Want: outcome.Findings, At: plantedFile, Says: unsetLinter,
			Run: v.onModule((*GoModule).Lint, linting(planted(unchecked), unsetLinter)),
		},
		{
			Check: lintCheck, Input: "an error that is checked",
			Want: outcome.Clean, At: plantedModule,
			Run: v.onModule((*GoModule).Lint, linting(planted(checked), unsetLinter)),
		},
		{
			Check: lintCheck, Input: unconfiguredInput,
			Want: outcome.CouldNotRun, Says: "golangci-lint has no configuration",
			Run: v.onModule((*GoModule).Lint, planted(checked)),
		},
		{
			Check: lintCheck, Input: "a lint that is not done at its run.timeout",
			Want: outcome.CouldNotRun, Says: "exited 143: it took longer than 1s",
			Run: v.onModule((*GoModule).Lint, limited(planted(slow()), "1s")),
		},
		{
			// It is done about when timeout, which takes whole seconds, ends it, so
			// either golangci-lint or timeout says that it took too long.
			Check: lintCheck, Input: "a lint that is done after its run.timeout",
			Want: outcome.CouldNotRun, Says: "it took longer than 1ns",
			Run: v.onModule((*GoModule).Lint, limited(planted(checked), "1ns")),
		},
		{
			Check: lintCheck, Input: "a lint that is done before its run.timeout",
			Want: outcome.Clean, At: plantedModule,
			Run: v.onModule((*GoModule).Lint, limited(planted(checked), "15m")),
		},
		{
			Check: suppressionsCheck, Input: "a temporary comment past its date",
			Want: outcome.Findings, At: plantedFile, Says: suppression.Expired,
			Run: v.onModule((*GoModule).Suppressions,
				silenced("pending: #1 owner:planted exp:2000-01-01")),
		},
		{
			Check: suppressionsCheck, Input: "a temporary comment before its date",
			Want: outcome.Clean, At: plantedFile,
			Run: v.onModule((*GoModule).Suppressions,
				silenced("pending: #1 owner:planted exp:9999-12-31")),
		},
		{
			Check: suppressionsCheck, Input: "a silenced file that does not parse",
			Want: outcome.CouldNotRun, Says: "read the comments",
			Run: v.onModule((*GoModule).Suppressions,
				planted("package main\n\nfunc main() { //nolint:errcheck\n")),
		},
	}
}

// onWorkspace returns a run of Configured on dir as the workspace.
func (v *GolangciLintValidate) onWorkspace(dir *core.Directory) func(context.Context) error {
	return func(ctx context.Context) error { return v.Configured(ctx, dir.AsWorkspace()) }
}

// onModule returns a run of check on the only Go module of dir as the workspace.
func (v *GolangciLintValidate) onModule(
	check func(*GoModule, context.Context) error, dir *core.Directory,
) func(context.Context) error {
	return func(ctx context.Context) error {
		modules, err := v.Modules(ctx, dir.AsWorkspace())
		if err != nil {
			return err
		}

		module, err := modules.Module(ctx, ".")
		if err != nil {
			return err
		}

		return check(module, ctx)
	}
}

// planted returns a Go module whose one file is source. It is of the standard
// library alone, so that linting it downloads nothing.
func planted(source string) *core.Directory {
	return core.NewDirectory().
		WithNewFile("go.mod", "module "+plantedModule+"\n\ngo 1.24\n").
		WithNewFile(plantedFile, source)
}

// linting returns dir with a configuration that turns on linter alone.
func linting(dir *core.Directory, linter string) *core.Directory {
	return dir.WithNewFile(plantedConfig, enabling(linter))
}

// limited returns dir with a configuration that turns on unsetLinter alone, and lets a
// run take timeout.
func limited(dir *core.Directory, timeout string) *core.Directory {
	return dir.WithNewFile(plantedConfig, enabling(unsetLinter)+"run:\n  timeout: "+timeout+"\n")
}

// enabling returns a configuration that turns on linter alone.
func enabling(linter string) string {
	return "version: \"2\"\nlinters:\n  default: none\n  enable: [" + linter + "]\n"
}

// slow returns a program that golangci-lint takes most of a minute to lint, and names the
// time, so that no cache holds what an earlier run found in it. Each of its types holds
// the one before it twice, so that the type checker, which compares two values of the
// last by every field, does twice the work for each.
func slow() string {
	var source strings.Builder

	fmt.Fprintf(&source, "%s\n// %d\ntype T0 = struct{ a, b int }\n\n", checked, time.Now().UnixNano())

	for i := range doublings {
		fmt.Fprintf(&source, "type T%d = struct{ a, b T%d }\n\n", i+1, i)
	}

	fmt.Fprintf(&source, "var first, second T%d\n\nvar _ = first == second\n", doublings)

	return source.String()
}
