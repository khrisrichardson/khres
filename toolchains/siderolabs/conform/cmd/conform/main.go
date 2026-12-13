// Package main is a Dagger module for conform, the policy enforcer for commits
// and pull requests, built from source at the commit of the tag pinned in
// env.yaml, with one method per subcommand.
//
// It builds conform from
// https://github.com/siderolabs/conform
// at the commit of the tag pinned in env.yaml, with this repository's own Go
// toolchain.
// It runs in the pinned Wolfi image, so nothing but dagger is needed on the
// host. Bindings regenerates commands.gen.go for that tag.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// dagger-generate/toolchains writes this file from templates/main.go.tmpl in
// toolchains/dagger/dagger/cmd/generate; edit the template, not this file.

import (
	_ "embed"
	"errors"

	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/workspace"
	"github.com/khrisrichardson/khres/toolchains/wolfi-dev/os/pkg/wolfios"

	"dagger.io/dagger/core"

	"dagger/conform/internal/dagger"
	gotool "dagger/conform/internal/dagger/clients/golang"
	"dagger/conform/internal/dagger/clients/wolfi"
)

//go:embed env.yaml
var envFile []byte

const (
	// repo is the git repository conform is built from.
	repo = "https://github.com/siderolabs/conform"
	// setter is the setter of the tag of repo to build, and of the commit it
	// names, tag@sha1:<hex>, in env.yaml.
	setter = "https://github.com/siderolabs/conform.git"
	// module is the directory of repo whose go.mod conform is built in.
	module = "."
	// pkg is the main package of conform, relative to module.
	pkg = "./cmd/conform"
	// bin is where conform is installed.
	bin = "/usr/local/bin/conform"
	// mount is where a source directory is mounted.
	mount = "/mnt"
)

// Conform runs conform in a container.
type Conform struct {
	// The container with conform as its entrypoint.
	Ctr *dagger.Container
}

// New builds conform at the tag pinned in env.yaml, with source
// mounted at /mnt as the working directory when given.
func New(
	// A directory for conform to work in.
	// +optional
	source *dagger.Directory,
) (*Conform, error) {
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
		WithExec([]string{"-o", "/out/conform", pkg}).
		Container().
		File("/out/conform")

	ctr := wolfi.New().Container(wolfi.WolfiContainerOpts{Packages: packages}).
		WithFile(bin, file).
		WithEntrypoint([]string{bin})
	if source != nil {
		ctr = ctr.WithMountedDirectory(mount, source).WithWorkdir(mount)
	}

	return &Conform{Ctr: ctr}, nil
}

// Binary returns conform itself, for another module to install in its own
// container.
func (m *Conform) Binary() *dagger.File {
	return m.Ctr.File(bin)
}

// wolfiPackages returns the Wolfi packages env.yaml pins, as apk add takes them:
// those conform runs with, such as git for a CLI that reads a repository's
// history, and none when it pins none.
func wolfiPackages() ([]string, error) {
	packages, err := wolfios.Packages(envFile)
	if err != nil && !errors.Is(err, wolfios.ErrNoPackages) {
		return nil, err
	}

	return packages, nil
}

// Pinned returns the tag of conform pinned in env.yaml, for a
// module that must build against the same one.
func (*Conform) Pinned() (string, error) {
	tag, _, err := workspace.PinnedCommit(envFile, setter)
	if err != nil {
		return "", err
	}

	return tag, nil
}

// WithCtr returns a Conform running in ctr.
func (*Conform) WithCtr(ctr *dagger.Container) *Conform {
	return &Conform{Ctr: ctr}
}

// WithExec runs conform with args and returns the Conform left after it.
func (m *Conform) WithExec(args []string) *Conform {
	return &Conform{
		Ctr: m.Ctr.WithExec(args, dagger.ContainerWithExecOpts{UseEntrypoint: true}),
	}
}

// Terminal opens an interactive shell in the container.
func (m *Conform) Terminal() *dagger.Container {
	return m.Ctr.WithShell([]string{"/bin/sh"})
}
