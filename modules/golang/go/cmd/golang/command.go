// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"cmp"
	"context"
	"slices"

	"dagger/golang/internal/dagger"
)

// Go toolchain verbs that get verb-specific settings in Container.
const (
	verbBuild = "build"
	verbFmt   = "fmt"
	verbList  = "list"
	verbMod   = "mod"
	verbTest  = "test"
	verbVet   = "vet"
)

// GolangCommand is one go subcommand and its arguments, run when its container is used.
type GolangCommand struct {
	// The Go module the command runs in.
	M *Golang

	// The go subcommand, such as "build" or "test".
	Verb string

	// Arguments after the subcommand.
	Args []string
}

// NewGolangCommand returns a GolangCommand for verb; nothing runs until its container is used.
func NewGolangCommand(g *Golang, verb string) *GolangCommand {
	return &GolangCommand{M: g, Verb: verb}
}

// WithExec appends flags and arguments to the go subcommand.
func (m *GolangCommand) WithExec(args []string) *GolangCommand {
	return &GolangCommand{
		M:    m.M,
		Verb: m.Verb,
		Args: append(slices.Clone(m.Args), args...),
	}
}

// Container returns the container that runs the go subcommand, with
// verb-specific environment variables set. The exec fails unless the
// subcommand exits as expect says, by default with status 0; a caller that
// judges the exit status itself, as go test's, asks for any.
func (m *GolangCommand) Container(
	// The exit statuses the exec accepts.
	// +optional
	expect dagger.ReturnType,
) *dagger.Container {
	// Resolve the workdir relative to /mnt only at the moment of execution.
	target := workDir(m.M.WorkDir)
	ctr := m.M.Ctr.WithWorkdir(target)
	args := m.Args

	switch m.Verb {
	case verbBuild:
		ctr = ctr.
			WithEnvVariable("CGO_ENABLED", "0").
			WithEnvVariable("GOFLAGS", "-ldflags=-s -w")
	case verbTest:
		// The timeout catches a hang. It is well over what the slowest Go
		// module's tests take, so a busy engine does not trip it, and under a
		// check job's limit, so a hang ends in the test's goroutine dump
		// rather than a killed job.
		ctr = ctr.
			WithEnvVariable("CGO_ENABLED", "1").
			WithEnvVariable("GOFLAGS", "-race -timeout=20m -v")
	case verbVet, verbFmt:
		ctr = ctr.WithEnvVariable("GOFLAGS", "-v")
	case verbList:
		ctr = ctr.WithEnvVariable("GOFLAGS", "-json")
	case verbMod:
		ctr = ctr.
			WithEnvVariable(goProxy, cmp.Or(m.M.ModuleProxy, "https://proxy.golang.org,direct")).
			WithEnvVariable(goSumDB, cmp.Or(m.M.ChecksumDatabase, "sum.golang.org"))
	}

	// With no arguments, test, vet, fmt and list cover every package.
	if len(args) == 0 {
		switch m.Verb {
		case verbTest, verbVet, verbFmt, verbList:
			args = []string{"./..."}
		}
	}

	opts := dagger.ContainerWithExecOpts{
		UseEntrypoint: true,
		Expect:        expect,
	}

	// Dagger 1.0 lets every exec reach Dagger by default, so verbs that run code
	// (generate, test, tool) need no privileged nesting.
	return ctr.WithExec(append([]string{m.Verb}, args...), opts)
}

// Changes runs the go subcommand and returns what it changed in the source
// mounted at /mnt: the files it wrote, added or removed, and no other, so
// applying them over a working tree leaves every other file as it was,
// including the .git, node_modules and vendor directories New leaves out.
func (m *GolangCommand) Changes() *dagger.Changeset {
	return m.Container("").Directory(mount).Changes(m.M.Ctr.Directory(mount))
}

// Terminal opens an interactive shell in the container the command ran in.
func (m *GolangCommand) Terminal() *dagger.Container {
	return m.Container("").WithShell([]string{"/bin/sh"})
}

// Stdout runs the go subcommand and returns its standard output.
func (m *GolangCommand) Stdout(ctx context.Context) (string, error) {
	return m.Container("").Stdout(ctx)
}

// Sync runs the go subcommand and returns the resulting container.
func (m *GolangCommand) Sync(ctx context.Context) (*dagger.Container, error) {
	return m.Container("").Sync(ctx)
}
