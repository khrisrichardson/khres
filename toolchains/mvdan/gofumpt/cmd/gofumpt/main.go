// Package main is a Dagger module for gofumpt, from the Wolfi package gofumpt
// pinned in env.yaml.
//
// It installs gofumpt from Wolfi's gofumpt package, at the version pinned in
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

	"dagger/gofumpt/internal/dagger"
	"dagger/gofumpt/internal/dagger/clients/wolfi"
)

//go:embed env.yaml
var envFile []byte

const (
	// setter is the setter of the version of gofumpt, the Wolfi package that
	// provides gofumpt, in env.yaml.
	setter = "https://packages.wolfi.dev/os?name=gofumpt"
	// bin is where the package installs gofumpt.
	bin = "/usr/bin/gofumpt"
	// mount is where the source directory is mounted.
	mount = "/mnt"
)

// Gofumpt runs gofumpt against a source directory.
type Gofumpt struct {
	// The container with gofumpt as its entrypoint.
	Ctr *dagger.Container

	// +private
	Args []string
}

// New installs gofumpt at the version pinned in env.yaml and, when
// source is given, mounts it with the working directory set to path inside it.
func New(
	// The source directory, usually the repository root.
	// +optional
	source *dagger.Directory,
	// Directory inside source to run from.
	// +optional
	// +default="."
	path string,
	// Arguments to gofumpt.
	// +optional
	args []string,
) (*Gofumpt, error) {
	packages, err := wolfiPackages()
	if err != nil {
		return nil, err
	}

	ctr := wolfi.New().Container(wolfi.WolfiContainerOpts{Packages: packages}).
		WithEntrypoint([]string{bin})
	if source != nil {
		ctr = ctr.WithMountedDirectory(mount, source).WithWorkdir(pathpkg.Join(mount, path))
	}

	return &Gofumpt{Ctr: ctr, Args: args}, nil
}

// Binary returns gofumpt itself, for another module to install in its own
// container.
func (m *Gofumpt) Binary() *dagger.File {
	return m.Ctr.File(bin)
}

// wolfiPackages returns the Wolfi packages env.yaml pins, as apk add takes them:
// gofumpt, which provides gofumpt, and any others gofumpt runs with, such as git
// for a CLI that reads a repository's history.
func wolfiPackages() ([]string, error) {
	return wolfios.Packages(envFile)
}

// Pinned returns the version of gofumpt pinned in env.yaml, for a
// module that must build against the same one.
func (*Gofumpt) Pinned() (string, error) {
	return workspace.Pinned(envFile, setter)
}

// WithCtr returns a Gofumpt running in ctr with the same arguments, such as
// one with an environment variable set.
func (m *Gofumpt) WithCtr(ctr *dagger.Container) *Gofumpt {
	return &Gofumpt{Ctr: ctr, Args: m.Args}
}

// Run runs gofumpt with the configured arguments and returns its output; it
// fails when gofumpt exits non-zero.
func (m *Gofumpt) Run(ctx context.Context) (string, error) {
	return m.Ctr.
		WithExec(m.Args, dagger.ContainerWithExecOpts{UseEntrypoint: true}).
		Stdout(ctx)
}

// Check runs gofumpt and fails when it prints anything, since gofumpt exits
// zero even when it has findings.
func (m *Gofumpt) Check(ctx context.Context) error {
	out, err := m.Run(ctx)
	if err != nil {
		return workspace.Explain(err)
	}

	if strings.TrimSpace(out) != "" {
		return fmt.Errorf("gofumpt found issues:\n%s", out)
	}

	return nil
}

// Directory runs gofumpt with the configured arguments and returns the source
// as gofumpt left it.
func (m *Gofumpt) Directory() *dagger.Directory {
	return m.Ctr.
		WithExec(m.Args, dagger.ContainerWithExecOpts{UseEntrypoint: true}).
		Directory(mount)
}

// Terminal opens an interactive shell where gofumpt would run.
func (m *Gofumpt) Terminal() *dagger.Container {
	return m.Ctr.WithShell([]string{"/bin/sh"})
}
