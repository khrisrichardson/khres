// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

// dagger-generate/toolchains writes this file from templates/command.go.tmpl in
// toolchains/dagger/dagger/cmd/generate; edit the template, not this file.

import (
	"context"
	"slices"

	"dagger/talemu/internal/dagger"
)

// TalemuCommand is one talemu subcommand and its arguments, run when its
// container is used.
type TalemuCommand struct {
	M *Talemu
	// The subcommand's first verb, or "" for talemu itself.
	Verb string
	Args []string
}

// NewTalemuCommand returns a TalemuCommand for verb, or for talemu
// itself when verb is ""; nothing runs until its container is used.
func NewTalemuCommand(m *Talemu, verb string) *TalemuCommand {
	return &TalemuCommand{M: m, Verb: verb}
}

// WithExec appends arguments to the subcommand.
func (c *TalemuCommand) WithExec(args []string) *TalemuCommand {
	return &TalemuCommand{
		M:    c.M,
		Verb: c.Verb,
		Args: append(slices.Clone(c.Args), args...),
	}
}

// Container returns the container with the subcommand queued to run.
func (c *TalemuCommand) Container() *dagger.Container {
	args := slices.Clone(c.Args)
	if c.Verb != "" {
		args = append([]string{c.Verb}, args...)
	}

	return c.M.Ctr.WithExec(args, dagger.ContainerWithExecOpts{UseEntrypoint: true})
}

// Stdout runs the subcommand and returns its output; it fails when the command does.
func (c *TalemuCommand) Stdout(ctx context.Context) (string, error) {
	return c.Container().Stdout(ctx)
}

// Sync runs the subcommand and returns the resulting container.
func (c *TalemuCommand) Sync(ctx context.Context) (*dagger.Container, error) {
	return c.Container().Sync(ctx)
}

// Directory returns the source mounted at /mnt after the subcommand has run.
func (c *TalemuCommand) Directory() *dagger.Directory {
	return c.Container().Directory(mount)
}

// Terminal opens an interactive shell where the subcommand would run.
func (c *TalemuCommand) Terminal() *dagger.Container {
	return c.Container().WithShell([]string{"/bin/sh"})
}
