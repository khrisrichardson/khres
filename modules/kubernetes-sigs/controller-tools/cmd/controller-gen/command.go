// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"slices"

	"dagger/controller-gen/internal/dagger"
)

// ControllerGenCommand accumulates controller-gen arguments before running them.
type ControllerGenCommand struct {
	M    *ControllerGen
	Args []string
}

// NewControllerGenCommand returns an empty command that runs on cg's container.
func NewControllerGenCommand(cg *ControllerGen) *ControllerGenCommand {
	return &ControllerGenCommand{M: cg}
}

// WithPaths appends a paths=<paths> argument selecting the Go packages to scan for markers.
func (m *ControllerGenCommand) WithPaths(paths string) *ControllerGenCommand {
	return m.WithExec([]string{"paths=" + paths})
}

// WithOutput appends an output:<generator>:<rule> argument, for example
// WithOutput("crd", "dir=config/crd/bases").
func (m *ControllerGenCommand) WithOutput(generator, rule string) *ControllerGenCommand {
	return m.WithExec([]string{"output:" + generator + ":" + rule})
}

// WithExec appends raw arguments; the generated generator and option methods call it.
func (m *ControllerGenCommand) WithExec(args []string) *ControllerGenCommand {
	return &ControllerGenCommand{
		M:    m.M,
		Args: append(slices.Clone(m.Args), args...),
	}
}

// Container returns the controller-gen container with the accumulated arguments queued to run.
func (m *ControllerGenCommand) Container() *dagger.Container {
	return m.M.Ctr.WithExec(m.Args, dagger.ContainerWithExecOpts{
		UseEntrypoint: true,
	})
}

// Stdout runs the command and returns its standard output.
func (m *ControllerGenCommand) Stdout(ctx context.Context) (string, error) {
	return m.Container().Stdout(ctx)
}

// Sync runs the command and returns the resulting container.
func (m *ControllerGenCommand) Sync(ctx context.Context) (*dagger.Container, error) {
	return m.Container().Sync(ctx)
}

// Directory runs the command and returns the source as it left it, such as with
// generated CRDs.
func (m *ControllerGenCommand) Directory() *dagger.Directory {
	return m.Container().Directory(mount)
}

// Terminal opens an interactive shell where the command would run.
func (m *ControllerGenCommand) Terminal() *dagger.Container {
	return m.Container().WithShell([]string{"/bin/sh"})
}
