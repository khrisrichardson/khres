// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome/control"
	"github.com/khrisrichardson/khres/modules/koalaman/shellcheck/pkg/directive"

	"dagger/shellcheck-validate/internal/dagger/clients/shellcheck"
)

// The checks that Planted controls, by DAG link.
const (
	lintCheck         = "dag://#ShellcheckValidateScript.lint"
	suppressionsCheck = "dag://#ShellcheckValidateScript.suppressions"
	shellBlocksCheck  = "dag://#ShellcheckValidateDocument.shellBlocks"
)

const (
	plantedScript   = "planted.sh"
	plantedDocument = "planted.md"
	// shebang starts a planted script.
	shebang = "#!/bin/sh\n"
	// unquoted has the fault of quoting, and quoted has none.
	unquoted = "echo $1\n"
	quoted   = "echo \"$1\"\n"
	// quoting is ShellCheck's rule for a variable that is not quoted.
	quoting = "SC2086"
	// unknownKey is a key of a .shellcheckrc that ShellCheck does not know, and
	// misconfigured a .shellcheckrc that has it.
	unknownKey    = "planted-key"
	misconfigured = unknownKey + "=true\n"
	// misconfiguration says that misconfigured is planted.
	misconfiguration = "a .shellcheckrc with an unknown key"
)

// Planted fails when a check of this module misses a planted problem.
//
// It fails too when one reports a planted input with no problem, or passes one it
// cannot judge.
//
// A release of ShellCheck that writes its comments another way could have a check
// find nothing, which reads as scripts with no problem. So this runs each check, on
// the pinned ShellCheck, over a workspace of planted files: one it must report,
// one it must pass, and one that must end could not run. It does not read the
// workspace, so it says nothing of what the workspace's own .shellcheckrc turns
// off.
//
// Its receipt examines each check, and finds each control that did not end as it
// must.
// +check
func (v *ShellcheckValidate) Planted(ctx context.Context) error {
	version, err := shellcheck.New().Pinned(ctx)
	run := outcome.NewRun("shellcheck-validate planted", version)

	if err == nil {
		err = control.Judge(ctx, run, v.controls()...)
	}

	if err != nil {
		outcome.Failed(run, declaration.Explain(err))
	}

	outcome.Record(ctx, run)

	return outcome.Err(run)
}

// controls returns the controls of each check of this module.
func (v *ShellcheckValidate) controls() []control.Control {
	const reason = "# shellcheck disable=" + quoting + " # planted\n"

	fence := func(body string) string { return "```sh\n" + body + "```\n" }

	return []control.Control{
		{
			Check: lintCheck, Input: "an unquoted variable",
			Want: outcome.Findings, At: plantedScript, Says: quoting,
			Run: v.onScript((*Script).Lint, shebang+unquoted, ""),
		},
		{
			Check: lintCheck, Input: "a quoted variable",
			Want: outcome.Clean, At: plantedScript,
			Run: v.onScript((*Script).Lint, shebang+quoted, ""),
		},
		{
			Check: lintCheck, Input: misconfiguration,
			Want: outcome.CouldNotRun, Says: unknownKey,
			Run: v.onScript((*Script).Lint, shebang+quoted, misconfigured),
		},
		{
			Check: suppressionsCheck, Input: "a directive that hides nothing",
			Want: outcome.Findings, At: plantedScript, Says: directive.HidesNothing,
			Run: v.onScript((*Script).Suppressions, shebang+reason+quoted, ""),
		},
		{
			Check: suppressionsCheck, Input: "a directive that hides a problem",
			Want: outcome.Clean, At: plantedScript,
			Run: v.onScript((*Script).Suppressions, shebang+reason+unquoted, ""),
		},
		{
			Check: suppressionsCheck, Input: misconfiguration,
			Want: outcome.CouldNotRun, Says: unknownKey,
			Run: v.onScript((*Script).Suppressions, shebang+reason+unquoted, misconfigured),
		},
		{
			Check: shellBlocksCheck, Input: "a block with an unquoted variable",
			Want: outcome.Findings, At: plantedDocument, Says: quoting,
			Run: v.onDocument(fence(unquoted), ""),
		},
		{
			Check: shellBlocksCheck, Input: "a block with a quoted variable",
			Want: outcome.Clean, At: plantedDocument,
			Run: v.onDocument(fence(quoted), ""),
		},
		{
			Check: shellBlocksCheck, Input: misconfiguration,
			Want: outcome.CouldNotRun, Says: unknownKey,
			Run: v.onDocument(fence(quoted), misconfigured),
		},
	}
}

// onScript returns a run of check on contents as the only script of a workspace
// whose .shellcheckrc holds configuration.
func (v *ShellcheckValidate) onScript(
	check func(*Script, context.Context) error, contents, configuration string,
) func(context.Context) error {
	return func(ctx context.Context) error {
		scripts, err := v.Scripts(ctx, workspace(plantedScript, contents, configuration))
		if err != nil {
			return err
		}

		script, err := scripts.Script(ctx, plantedScript)
		if err != nil {
			return err
		}

		return check(script, ctx)
	}
}

// onDocument returns a run of ShellBlocks on contents as the only Markdown file of
// a workspace whose .shellcheckrc holds configuration.
func (v *ShellcheckValidate) onDocument(
	contents, configuration string,
) func(context.Context) error {
	return func(ctx context.Context) error {
		documents, err := v.Documents(ctx, workspace(plantedDocument, contents, configuration))
		if err != nil {
			return err
		}

		document, err := documents.Document(ctx, plantedDocument)
		if err != nil {
			return err
		}

		return document.ShellBlocks(ctx)
	}
}

// workspace returns a workspace of contents, the file at path, and of a
// .shellcheckrc that holds configuration.
func workspace(path, contents, configuration string) *core.Workspace {
	return core.NewDirectory().
		WithNewFile(path, contents).
		WithNewFile(".shellcheckrc", configuration).
		AsWorkspace()
}
