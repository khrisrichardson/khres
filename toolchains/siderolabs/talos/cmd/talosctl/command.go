// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

// dagger-generate/toolchains writes this file from templates/command.go.tmpl in
// toolchains/dagger/dagger/cmd/generate; edit the template, not this file.

import (
	"context"
	"slices"

	"dagger/talosctl/internal/dagger"
)

// TalosctlCommand is one talosctl subcommand and its arguments, run when its
// container is used.
type TalosctlCommand struct {
	M *Talosctl
	// The subcommand's first verb, or "" for talosctl itself.
	Verb string
	Args []string
}

// NewTalosctlCommand returns a TalosctlCommand for verb, or for talosctl
// itself when verb is ""; nothing runs until its container is used.
func NewTalosctlCommand(m *Talosctl, verb string) *TalosctlCommand {
	return &TalosctlCommand{M: m, Verb: verb}
}

// WithExec appends arguments to the subcommand.
func (c *TalosctlCommand) WithExec(args []string) *TalosctlCommand {
	return &TalosctlCommand{
		M:    c.M,
		Verb: c.Verb,
		Args: append(slices.Clone(c.Args), args...),
	}
}

// Container returns the container with the subcommand queued to run.
func (c *TalosctlCommand) Container() *dagger.Container {
	args := slices.Clone(c.Args)
	if c.Verb != "" {
		args = append([]string{c.Verb}, args...)
	}

	return c.M.Ctr.WithExec(args, dagger.ContainerWithExecOpts{UseEntrypoint: true})
}

// Stdout runs the subcommand and returns its output; it fails when the command does.
func (c *TalosctlCommand) Stdout(ctx context.Context) (string, error) {
	return c.Container().Stdout(ctx)
}

// Sync runs the subcommand and returns the resulting container.
func (c *TalosctlCommand) Sync(ctx context.Context) (*dagger.Container, error) {
	return c.Container().Sync(ctx)
}

// Directory returns the source mounted at /mnt after the subcommand has run.
func (c *TalosctlCommand) Directory() *dagger.Directory {
	return c.Container().Directory(mount)
}

// Terminal opens an interactive shell where the subcommand would run.
func (c *TalosctlCommand) Terminal() *dagger.Container {
	return c.Container().WithShell([]string{"/bin/sh"})
}
