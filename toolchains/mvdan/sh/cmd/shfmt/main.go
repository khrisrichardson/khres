// Package main is a Dagger module for shfmt, from the Wolfi package shfmt
// pinned in env.yaml.
//
// It installs shfmt from Wolfi's shfmt package, at the version pinned in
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
	"fmt"
	pathpkg "path"
	"strings"

	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/workspace"
	"github.com/khrisrichardson/khres/toolchains/wolfi-dev/os/pkg/wolfios"

	"dagger/shfmt/internal/dagger"
	"dagger/shfmt/internal/dagger/clients/wolfi"
)

//go:embed env.yaml
var envFile []byte

const (
	// setter is the setter of the version of shfmt, the Wolfi package that
	// provides shfmt, in env.yaml.
	setter = "https://packages.wolfi.dev/os?name=shfmt"
	// bin is where the package installs shfmt.
	bin = "/usr/bin/shfmt"
	// mount is where the source directory is mounted.
	mount = "/mnt"
)

// Shfmt runs shfmt against a source directory.
type Shfmt struct {
	// The container with shfmt as its entrypoint.
	Ctr *dagger.Container

	// +private
	Args []string
}

// New installs shfmt at the version pinned in env.yaml and, when
// source is given, mounts it with the working directory set to path inside it.
func New(
	// The source directory, usually the repository root.
	// +optional
	source *dagger.Directory,
	// Directory inside source to run from.
	// +optional
	// +default="."
	path string,
	// Arguments to shfmt.
	// +optional
	args []string,
) (*Shfmt, error) {
	packages, err := wolfiPackages()
	if err != nil {
		return nil, err
	}

	ctr := wolfi.New().Container(wolfi.WolfiContainerOpts{Packages: packages}).
		WithEntrypoint([]string{bin})
	if source != nil {
		ctr = ctr.WithMountedDirectory(mount, source).WithWorkdir(pathpkg.Join(mount, path))
	}

	return &Shfmt{Ctr: ctr, Args: args}, nil
}

// Binary returns shfmt itself, for another module to install in its own
// container.
func (m *Shfmt) Binary() *dagger.File {
	return m.Ctr.File(bin)
}

// wolfiPackages returns the Wolfi packages env.yaml pins, as apk add takes them:
// shfmt, which provides shfmt, and any others shfmt runs with, such as git
// for a CLI that reads a repository's history.
func wolfiPackages() ([]string, error) {
	return wolfios.Packages(envFile)
}

// Pinned returns the version of shfmt pinned in env.yaml, for a
// module that must build against the same one.
func (*Shfmt) Pinned() (string, error) {
	return workspace.Pinned(envFile, setter)
}

// WithCtr returns a Shfmt running in ctr with the same arguments, such as
// one with an environment variable set.
func (m *Shfmt) WithCtr(ctr *dagger.Container) *Shfmt {
	return &Shfmt{Ctr: ctr, Args: m.Args}
}

// Run runs shfmt with the configured arguments and returns its output; it
// fails when shfmt exits non-zero.
func (m *Shfmt) Run(ctx context.Context) (string, error) {
	return m.Ctr.
		WithExec(m.Args, dagger.ContainerWithExecOpts{UseEntrypoint: true}).
		Stdout(ctx)
}

// Check runs shfmt and fails when it prints anything, since shfmt exits
// zero even when it has findings.
func (m *Shfmt) Check(ctx context.Context) error {
	out, err := m.Run(ctx)
	if err != nil {
		return workspace.Explain(err)
	}

	if strings.TrimSpace(out) != "" {
		return fmt.Errorf("shfmt found issues:\n%s", out)
	}

	return nil
}

// Directory runs shfmt with the configured arguments and returns the source
// as shfmt left it.
func (m *Shfmt) Directory() *dagger.Directory {
	return m.Ctr.
		WithExec(m.Args, dagger.ContainerWithExecOpts{UseEntrypoint: true}).
		Directory(mount)
}

// Terminal opens an interactive shell where shfmt would run.
func (m *Shfmt) Terminal() *dagger.Container {
	return m.Ctr.WithShell([]string{"/bin/sh"})
}
