// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

// dagger-generate/toolchains writes this file from templates/command.go.tmpl in
// toolchains/dagger/dagger/cmd/generate; edit the template, not this file.

import (
	"context"
	"slices"

	"dagger/cosign/internal/dagger"
)

// CosignCommand is one cosign subcommand and its arguments, run when its
// container is used.
type CosignCommand struct {
	M *Cosign
	// The subcommand's first verb, or "" for cosign itself.
	Verb string
	Args []string
}

// NewCosignCommand returns a CosignCommand for verb, or for cosign
// itself when verb is ""; nothing runs until its container is used.
func NewCosignCommand(m *Cosign, verb string) *CosignCommand {
	return &CosignCommand{M: m, Verb: verb}
}

// WithExec appends arguments to the subcommand.
func (c *CosignCommand) WithExec(args []string) *CosignCommand {
	return &CosignCommand{
		M:    c.M,
		Verb: c.Verb,
		Args: append(slices.Clone(c.Args), args...),
	}
}

// Container returns the container with the subcommand queued to run.
func (c *CosignCommand) Container() *dagger.Container {
	args := slices.Clone(c.Args)
	if c.Verb != "" {
		args = append([]string{c.Verb}, args...)
	}

	return c.M.Ctr.WithExec(args, dagger.ContainerWithExecOpts{UseEntrypoint: true})
}

// Stdout runs the subcommand and returns its output; it fails when the command does.
func (c *CosignCommand) Stdout(ctx context.Context) (string, error) {
	return c.Container().Stdout(ctx)
}

// Sync runs the subcommand and returns the resulting container.
func (c *CosignCommand) Sync(ctx context.Context) (*dagger.Container, error) {
	return c.Container().Sync(ctx)
}

// Directory returns the source mounted at /mnt after the subcommand has run.
func (c *CosignCommand) Directory() *dagger.Directory {
	return c.Container().Directory(mount)
}

// Terminal opens an interactive shell where the subcommand would run.
func (c *CosignCommand) Terminal() *dagger.Container {
	return c.Container().WithShell([]string{"/bin/sh"})
}
