// Package main is a Dagger module for actionlint, from the Wolfi package
// actionlint pinned in env.yaml.
//
// It installs actionlint from Wolfi's actionlint package, at the version pinned in
// env.yaml.
// It runs in the pinned Wolfi image, so nothing but dagger is needed on the
// host.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// dagger-generate/toolchains writes this file from templates/flag.go.tmpl in
// toolchains/dagger/dagger/cmd/generate; edit the template, not this file.

import (
	"context"
	_ "embed"
	pathpkg "path"

	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/workspace"
	"github.com/khrisrichardson/khres/toolchains/wolfi-dev/os/pkg/wolfios"

	"dagger/actionlint/internal/dagger"
	"dagger/actionlint/internal/dagger/clients/wolfi"
)

//go:embed env.yaml
var envFile []byte

const (
	// setter is the setter of the version of actionlint, the Wolfi package that
	// provides actionlint, in env.yaml.
	setter = "https://packages.wolfi.dev/os?name=actionlint"
	// bin is where the package installs actionlint.
	bin = "/usr/bin/actionlint"
	// mount is where the source directory is mounted.
	mount = "/mnt"
)

// Actionlint runs actionlint against a source directory.
type Actionlint struct {
	// The container with actionlint as its entrypoint.
	Ctr *dagger.Container

	// +private
	Args []string
}

// New installs actionlint at the version pinned in env.yaml and, when
// source is given, mounts it with the working directory set to path inside it.
func New(
	// The source directory, usually the repository root.
	// +optional
	source *dagger.Directory,
	// Directory inside source to run from.
	// +optional
	// +default="."
	path string,
	// Arguments to actionlint.
	// +optional
	args []string,
) (*Actionlint, error) {
	packages, err := wolfiPackages()
	if err != nil {
		return nil, err
	}

	ctr := wolfi.New().Container(wolfi.WolfiContainerOpts{Packages: packages}).
		WithEntrypoint([]string{bin})
	if source != nil {
		ctr = ctr.WithMountedDirectory(mount, source).WithWorkdir(pathpkg.Join(mount, path))
	}

	return &Actionlint{Ctr: ctr, Args: args}, nil
}

// Binary returns actionlint itself, for another module to install in its own
// container.
func (m *Actionlint) Binary() *dagger.File {
	return m.Ctr.File(bin)
}

// wolfiPackages returns the Wolfi packages env.yaml pins, as apk add takes them:
// actionlint, which provides actionlint, and any others actionlint runs with, such as git
// for a CLI that reads a repository's history.
func wolfiPackages() ([]string, error) {
	return wolfios.Packages(envFile)
}

// Pinned returns the version of actionlint pinned in env.yaml, for a
// module that must build against the same one.
func (*Actionlint) Pinned() (string, error) {
	return workspace.Pinned(envFile, setter)
}

// WithCtr returns a Actionlint running in ctr with the same arguments, such as
// one with an environment variable set.
func (m *Actionlint) WithCtr(ctr *dagger.Container) *Actionlint {
	return &Actionlint{Ctr: ctr, Args: m.Args}
}

// Run runs actionlint with the configured arguments and returns its output; it
// fails when actionlint exits non-zero.
func (m *Actionlint) Run(ctx context.Context) (string, error) {
	return m.Ctr.
		WithExec(m.Args, dagger.ContainerWithExecOpts{UseEntrypoint: true}).
		Stdout(ctx)
}

// Check runs actionlint and fails when it exits non-zero.
func (m *Actionlint) Check(ctx context.Context) error {
	_, err := m.Run(ctx)

	return workspace.Explain(err)
}

// Directory runs actionlint with the configured arguments and returns the source
// as actionlint left it.
func (m *Actionlint) Directory() *dagger.Directory {
	return m.Ctr.
		WithExec(m.Args, dagger.ContainerWithExecOpts{UseEntrypoint: true}).
		Directory(mount)
}

// Terminal opens an interactive shell where actionlint would run.
func (m *Actionlint) Terminal() *dagger.Container {
	return m.Ctr.WithShell([]string{"/bin/sh"})
}
