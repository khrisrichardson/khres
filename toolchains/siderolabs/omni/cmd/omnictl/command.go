// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

// dagger-generate/toolchains writes this file from templates/command.go.tmpl in
// toolchains/dagger/dagger/cmd/generate; edit the template, not this file.

import (
	"context"
	"slices"

	"dagger/omnictl/internal/dagger"
)

// OmnictlCommand is one omnictl subcommand and its arguments, run when its
// container is used.
type OmnictlCommand struct {
	M *Omnictl
	// The subcommand's first verb, or "" for omnictl itself.
	Verb string
	Args []string
}

// NewOmnictlCommand returns a OmnictlCommand for verb, or for omnictl
// itself when verb is ""; nothing runs until its container is used.
func NewOmnictlCommand(m *Omnictl, verb string) *OmnictlCommand {
	return &OmnictlCommand{M: m, Verb: verb}
}

// WithExec appends arguments to the subcommand.
func (c *OmnictlCommand) WithExec(args []string) *OmnictlCommand {
	return &OmnictlCommand{
		M:    c.M,
		Verb: c.Verb,
		Args: append(slices.Clone(c.Args), args...),
	}
}

// Container returns the container with the subcommand queued to run.
func (c *OmnictlCommand) Container() *dagger.Container {
	args := slices.Clone(c.Args)
	if c.Verb != "" {
		args = append([]string{c.Verb}, args...)
	}

	return c.M.Ctr.WithExec(args, dagger.ContainerWithExecOpts{UseEntrypoint: true})
}

// Stdout runs the subcommand and returns its output; it fails when the command does.
func (c *OmnictlCommand) Stdout(ctx context.Context) (string, error) {
	return c.Container().Stdout(ctx)
}

// Sync runs the subcommand and returns the resulting container.
func (c *OmnictlCommand) Sync(ctx context.Context) (*dagger.Container, error) {
	return c.Container().Sync(ctx)
}

// Directory returns the source mounted at /mnt after the subcommand has run.
func (c *OmnictlCommand) Directory() *dagger.Directory {
	return c.Container().Directory(mount)
}

// Terminal opens an interactive shell where the subcommand would run.
func (c *OmnictlCommand) Terminal() *dagger.Container {
	return c.Container().WithShell([]string{"/bin/sh"})
}
