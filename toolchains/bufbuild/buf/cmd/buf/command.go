// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

// dagger-generate/toolchains writes this file from templates/command.go.tmpl in
// toolchains/dagger/dagger/cmd/generate; edit the template, not this file.

import (
	"context"
	"slices"

	"dagger/buf/internal/dagger"
)

// BufCommand is one buf subcommand and its arguments, run when its
// container is used.
type BufCommand struct {
	M *Buf
	// The subcommand's first verb, or "" for buf itself.
	Verb string
	Args []string
}

// NewBufCommand returns a BufCommand for verb, or for buf
// itself when verb is ""; nothing runs until its container is used.
func NewBufCommand(m *Buf, verb string) *BufCommand {
	return &BufCommand{M: m, Verb: verb}
}

// WithExec appends arguments to the subcommand.
func (c *BufCommand) WithExec(args []string) *BufCommand {
	return &BufCommand{
		M:    c.M,
		Verb: c.Verb,
		Args: append(slices.Clone(c.Args), args...),
	}
}

// Container returns the container with the subcommand queued to run.
func (c *BufCommand) Container() *dagger.Container {
	args := slices.Clone(c.Args)
	if c.Verb != "" {
		args = append([]string{c.Verb}, args...)
	}

	return c.M.Ctr.WithExec(args, dagger.ContainerWithExecOpts{UseEntrypoint: true})
}

// Stdout runs the subcommand and returns its output; it fails when the command does.
func (c *BufCommand) Stdout(ctx context.Context) (string, error) {
	return c.Container().Stdout(ctx)
}

// Sync runs the subcommand and returns the resulting container.
func (c *BufCommand) Sync(ctx context.Context) (*dagger.Container, error) {
	return c.Container().Sync(ctx)
}

// Directory returns the source mounted at /mnt after the subcommand has run.
func (c *BufCommand) Directory() *dagger.Directory {
	return c.Container().Directory(mount)
}

// Terminal opens an interactive shell where the subcommand would run.
func (c *BufCommand) Terminal() *dagger.Container {
	return c.Container().WithShell([]string{"/bin/sh"})
}
