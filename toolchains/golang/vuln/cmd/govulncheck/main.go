// Package main is a Dagger module for govulncheck, from the Wolfi package
// govulncheck pinned in env.yaml.
//
// It installs govulncheck from Wolfi's govulncheck package, at the version pinned in
// env.yaml.
// govulncheck reads Go code, so it runs in this repository's Go toolchain, with the source
// mounted, and nothing but dagger is needed on the host.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// dagger-generate/toolchains writes this file from templates/flag.go.tmpl in
// toolchains/dagger/dagger/cmd/generate; edit the template, not this file.

import (
	"context"
	_ "embed"

	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/workspace"
	"github.com/khrisrichardson/khres/toolchains/wolfi-dev/os/pkg/wolfios"

	"dagger/govulncheck/internal/dagger"
	gotool "dagger/govulncheck/internal/dagger/clients/golang"
	"dagger/govulncheck/internal/dagger/clients/wolfi"
)

//go:embed env.yaml
var envFile []byte

const (
	// setter is the setter of the version of govulncheck, the Wolfi package that
	// provides govulncheck, in env.yaml.
	setter = "https://packages.wolfi.dev/os?name=govulncheck"
	// bin is where the package installs govulncheck.
	bin = "/usr/bin/govulncheck"
	// mount is where the source directory is mounted.
	mount = "/mnt"
)

// Govulncheck runs govulncheck against a source directory.
type Govulncheck struct {
	// The container with govulncheck as its entrypoint.
	Ctr *dagger.Container

	// +private
	Args []string
}

// New installs govulncheck at the version pinned in env.yaml and, when
// source is given, mounts it with the working directory set to path inside it.
func New(
	// The source directory, usually the repository root.
	// +optional
	source *dagger.Directory,
	// Directory inside source to run from.
	// +optional
	// +default="."
	path string,
	// Arguments to govulncheck.
	// +optional
	// +default=["./..."]
	args []string,
) (*Govulncheck, error) {
	packages, err := wolfiPackages()
	if err != nil {
		return nil, err
	}

	ctr := wolfi.New().Container(wolfi.WolfiContainerOpts{Packages: packages}).
		WithEntrypoint([]string{bin})
	// govulncheck reads Go code, so it runs in the Go toolchain, which mounts source
	// at mount, with the Go module and build caches.
	ctr = gotool.New(gotool.GolangOpts{Source: source}).WithWorkDir(path).Ctr().
		WithFile(bin, ctr.File(bin)).
		WithEntrypoint([]string{bin})

	return &Govulncheck{Ctr: ctr, Args: args}, nil
}

// Binary returns govulncheck itself, for another module to install in its own
// container.
func (m *Govulncheck) Binary() *dagger.File {
	return m.Ctr.File(bin)
}

// wolfiPackages returns the Wolfi packages env.yaml pins, as apk add takes them:
// govulncheck, which provides govulncheck, and any others govulncheck runs with, such as git
// for a CLI that reads a repository's history.
func wolfiPackages() ([]string, error) {
	return wolfios.Packages(envFile)
}

// Pinned returns the version of govulncheck pinned in env.yaml, for a
// module that must build against the same one.
func (*Govulncheck) Pinned() (string, error) {
	return workspace.Pinned(envFile, setter)
}

// WithCtr returns a Govulncheck running in ctr with the same arguments, such as
// one with an environment variable set.
func (m *Govulncheck) WithCtr(ctr *dagger.Container) *Govulncheck {
	return &Govulncheck{Ctr: ctr, Args: m.Args}
}

// Run runs govulncheck with the configured arguments and returns its output; it
// fails when govulncheck exits non-zero.
func (m *Govulncheck) Run(ctx context.Context) (string, error) {
	return m.Ctr.
		WithExec(m.Args, dagger.ContainerWithExecOpts{UseEntrypoint: true}).
		Stdout(ctx)
}

// Check runs govulncheck and fails when it exits non-zero.
func (m *Govulncheck) Check(ctx context.Context) error {
	_, err := m.Run(ctx)

	return workspace.Explain(err)
}

// Directory runs govulncheck with the configured arguments and returns the source
// as govulncheck left it.
func (m *Govulncheck) Directory() *dagger.Directory {
	return m.Ctr.
		WithExec(m.Args, dagger.ContainerWithExecOpts{UseEntrypoint: true}).
		Directory(mount)
}

// Terminal opens an interactive shell where govulncheck would run.
func (m *Govulncheck) Terminal() *dagger.Container {
	return m.Ctr.WithShell([]string{"/bin/sh"})
}
