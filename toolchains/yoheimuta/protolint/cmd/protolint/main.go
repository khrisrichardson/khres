// Package main is a Dagger module for protolint, which lints Protocol Buffers
// files, built from source at the commit of the tag pinned in env.yaml.
//
// It builds protolint from
// https://github.com/yoheimuta/protolint
// at the commit of the tag pinned in env.yaml, with this repository's own Go
// toolchain.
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
	"errors"
	pathpkg "path"

	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/workspace"
	"github.com/khrisrichardson/khres/toolchains/wolfi-dev/os/pkg/wolfios"

	"dagger.io/dagger/core"

	"dagger/protolint/internal/dagger"
	gotool "dagger/protolint/internal/dagger/clients/golang"
	"dagger/protolint/internal/dagger/clients/wolfi"
)

//go:embed env.yaml
var envFile []byte

const (
	// repo is the git repository protolint is built from.
	repo = "https://github.com/yoheimuta/protolint"
	// setter is the setter of the tag of repo to build, and of the commit it
	// names, tag@sha1:<hex>, in env.yaml.
	setter = "https://github.com/yoheimuta/protolint.git"
	// module is the directory of repo whose go.mod protolint is built in.
	module = "."
	// pkg is the main package of protolint, relative to module.
	pkg = "./cmd/protolint"
	// bin is where protolint is installed.
	bin = "/usr/local/bin/protolint"
	// mount is where the source directory is mounted.
	mount = "/mnt"
)

// Protolint runs protolint against a source directory.
type Protolint struct {
	// The container with protolint as its entrypoint.
	Ctr *dagger.Container

	// +private
	Args []string
}

// New builds protolint at the tag pinned in env.yaml and, when
// source is given, mounts it with the working directory set to path inside it.
func New(
	// The source directory, usually the repository root.
	// +optional
	source *dagger.Directory,
	// Directory inside source to run from.
	// +optional
	// +default="."
	path string,
	// Arguments to protolint.
	// +optional
	// +default=["lint","."]
	args []string,
) (*Protolint, error) {
	packages, err := wolfiPackages()
	if err != nil {
		return nil, err
	}

	_, commit, err := workspace.PinnedCommit(envFile, setter)
	if err != nil {
		return nil, err
	}

	// The commit, not the tag: a tag can be moved, and the git pin transformer
	// writes the commit a moved tag names, so the move shows in review.
	file := gotool.New(gotool.GolangOpts{Source: core.Git(repo).Commit(commit).Tree()}).
		WithWorkDir(module).
		Build().
		WithExec([]string{"-o", "/out/protolint", pkg}).
		Container().
		File("/out/protolint")

	ctr := wolfi.New().Container(wolfi.WolfiContainerOpts{Packages: packages}).
		WithFile(bin, file).
		WithEntrypoint([]string{bin})
	if source != nil {
		ctr = ctr.WithMountedDirectory(mount, source).WithWorkdir(pathpkg.Join(mount, path))
	}

	return &Protolint{Ctr: ctr, Args: args}, nil
}

// Binary returns protolint itself, for another module to install in its own
// container.
func (m *Protolint) Binary() *dagger.File {
	return m.Ctr.File(bin)
}

// wolfiPackages returns the Wolfi packages env.yaml pins, as apk add takes them:
// those protolint runs with, such as git for a CLI that reads a repository's
// history, and none when it pins none.
func wolfiPackages() ([]string, error) {
	packages, err := wolfios.Packages(envFile)
	if err != nil && !errors.Is(err, wolfios.ErrNoPackages) {
		return nil, err
	}

	return packages, nil
}

// Pinned returns the tag of protolint pinned in env.yaml, for a
// module that must build against the same one.
func (*Protolint) Pinned() (string, error) {
	tag, _, err := workspace.PinnedCommit(envFile, setter)
	if err != nil {
		return "", err
	}

	return tag, nil
}

// WithCtr returns a Protolint running in ctr with the same arguments, such as
// one with an environment variable set.
func (m *Protolint) WithCtr(ctr *dagger.Container) *Protolint {
	return &Protolint{Ctr: ctr, Args: m.Args}
}

// Run runs protolint with the configured arguments and returns its output; it
// fails when protolint exits non-zero.
func (m *Protolint) Run(ctx context.Context) (string, error) {
	return m.Ctr.
		WithExec(m.Args, dagger.ContainerWithExecOpts{UseEntrypoint: true}).
		Stdout(ctx)
}

// Check runs protolint and fails when it exits non-zero.
func (m *Protolint) Check(ctx context.Context) error {
	_, err := m.Run(ctx)

	return workspace.Explain(err)
}

// Directory runs protolint with the configured arguments and returns the source
// as protolint left it.
func (m *Protolint) Directory() *dagger.Directory {
	return m.Ctr.
		WithExec(m.Args, dagger.ContainerWithExecOpts{UseEntrypoint: true}).
		Directory(mount)
}

// Terminal opens an interactive shell where protolint would run.
func (m *Protolint) Terminal() *dagger.Container {
	return m.Ctr.WithShell([]string{"/bin/sh"})
}
