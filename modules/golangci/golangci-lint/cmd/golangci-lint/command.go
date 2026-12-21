// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"dagger/golangci-lint/internal/dagger"
)

// GolangciLintCommand is one golangci-lint subcommand and its arguments.
type GolangciLintCommand struct {
	M    *GolangciLint
	Verb string
	Args []string
}

// NewGolangciLintCommand creates a lazy command reference.
func NewGolangciLintCommand(m *GolangciLint, verb string) *GolangciLintCommand {
	return &GolangciLintCommand{M: m, Verb: verb}
}

// WithExec appends arguments to the subcommand.
func (c *GolangciLintCommand) WithExec(args []string) *GolangciLintCommand {
	return &GolangciLintCommand{
		M:    c.M,
		Verb: c.Verb,
		Args: append(append([]string{}, c.Args...), args...),
	}
}

// Container runs the subcommand and returns the resulting container. The exec
// fails unless the subcommand exits as expect says, by default with status 0;
// a caller that judges the exit status itself, as a lint's receipt does, asks
// for any.
func (c *GolangciLintCommand) Container(
	// The exit statuses the exec accepts.
	// +optional
	expect dagger.ReturnType,
) *dagger.Container {
	return c.M.Ctr.WithExec(
		append([]string{c.Verb}, c.Args...),
		dagger.ContainerWithExecOpts{UseEntrypoint: true, Expect: expect},
	)
}

// Stdout runs the subcommand and returns its output; it fails when the command does.
func (c *GolangciLintCommand) Stdout(ctx context.Context) (string, error) {
	return c.Container("").Stdout(ctx)
}

// Changes runs the subcommand and returns what it changed in the source, such
// as what "run --fix" or "fmt" rewrote: the files it wrote, added or removed,
// and no other.
func (c *GolangciLintCommand) Changes() *dagger.Changeset {
	return c.Container("").Directory(mount).Changes(c.M.Ctr.Directory(mount))
}

// Sync runs the subcommand and returns the resulting container.
func (c *GolangciLintCommand) Sync(ctx context.Context) (*dagger.Container, error) {
	return c.Container("").Sync(ctx)
}

// Terminal opens an interactive shell where the subcommand would run.
func (c *GolangciLintCommand) Terminal() *dagger.Container {
	return c.Container("").WithShell([]string{"/bin/sh"})
}
