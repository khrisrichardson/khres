// Package main is a Dagger module that checks the workspace for secrets with
// betterleaks.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"

	"dagger/betterleaks-validate/internal/dagger"
	"dagger/betterleaks-validate/internal/dagger/clients/betterleaks"
)

// config is the workspace's betterleaks configuration: the default rules, and
// the values that name a secret rather than hold one.
const config = ".betterleaks.toml"

// BetterleaksValidate checks the workspace for secrets with betterleaks.
type BetterleaksValidate struct{}

// secretsFiles is what Secrets reads: every file, since a secret may be in any.
var secretsFiles = declaration.Files{Inputs: declaration.AllFiles}

// Secrets fails when betterleaks finds a secret in a file of the workspace.
//
// It scans the files Git would commit, with the rules in .betterleaks.toml,
// which are betterleaks's defaults with the values that only name a secret
// allowed. Each finding is printed with its file and line and the secret
// redacted, and none is sent to a provider to validate it. The Git history is
// not scanned: the workspace holds no .git.
// +check
func (*BetterleaksValidate) Secrets(ctx context.Context, ws *dagger.Workspace) error {
	_, err := betterleaks.New(betterleaks.BetterleaksOpts{Source: secretsFiles.Source(ws)}).
		Dir().
		WithExec([]string{
			"--no-banner", "--no-color", "--verbose", "--redact", "--config=" + config, ".",
		}).
		Stdout(ctx)

	return declaration.Explain(err)
}
