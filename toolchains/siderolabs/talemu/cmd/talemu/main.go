// Package main is a Dagger module for talemu, the Talos machine emulator, built
// from source at the commit of the branch pinned in env.yaml, with one method
// per subcommand.
//
// It builds talemu from
// https://github.com/siderolabs/talemu
// at the commit of the branch pinned in env.yaml, with this repository's own Go
// toolchain.
// It runs in the pinned Wolfi image, so nothing but dagger is needed on the
// host. Bindings regenerates commands.gen.go for that branch.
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

	"dagger/talemu/internal/dagger"
	gotool "dagger/talemu/internal/dagger/clients/golang"
	"dagger/talemu/internal/dagger/clients/wolfi"
)

//go:embed env.yaml
var envFile []byte

const (
	// repo is the git repository talemu is built from.
	repo = "https://github.com/siderolabs/talemu"
	// setter is the setter of the branch of repo to build, and of the commit
	// at its head, branch@sha1:<hex>, in env.yaml.
	setter = "https://github.com/siderolabs/talemu.git"
	// module is the directory of repo whose go.mod talemu is built in.
	module = "."
	// pkg is the main package of talemu, relative to module.
	pkg = "./cmd/talemu"
	// bin is where talemu is installed.
	bin = "/usr/local/bin/talemu"
	// mount is where a source directory is mounted.
	mount = "/mnt"
)

// Talemu runs talemu in a container.
type Talemu struct {
	// The container with talemu as its entrypoint.
	Ctr *dagger.Container
}

// New builds talemu at the branch pinned in env.yaml, with source
// mounted at /mnt as the working directory when given.
func New(
	// A directory for talemu to work in.
	// +optional
	source *dagger.Directory,
) (*Talemu, error) {
	packages, err := wolfiPackages()
	if err != nil {
		return nil, err
	}

	_, commit, err := workspace.PinnedCommit(envFile, setter)
	if err != nil {
		return nil, err
	}

	// The commit, not the branch: a branch moves, and the git pin transformer
	// writes the commit at its head, so each move shows in review.
	file := gotool.New(gotool.GolangOpts{Source: core.Git(repo).Commit(commit).Tree()}).
		WithWorkDir(module).
		Build().
		WithExec([]string{"-o", "/out/talemu", pkg}).
		Container().
		File("/out/talemu")

	ctr := wolfi.New().Container(wolfi.WolfiContainerOpts{Packages: packages}).
		WithFile(bin, file).
		WithEntrypoint([]string{bin})
	if source != nil {
		ctr = ctr.WithMountedDirectory(mount, source).WithWorkdir(mount)
	}

	return &Talemu{Ctr: ctr}, nil
}

// Binary returns talemu itself, for another module to install in its own
// container.
func (m *Talemu) Binary() *dagger.File {
	return m.Ctr.File(bin)
}

// wolfiPackages returns the Wolfi packages env.yaml pins, as apk add takes them:
// those talemu runs with, such as git for a CLI that reads a repository's
// history, and none when it pins none.
func wolfiPackages() ([]string, error) {
	packages, err := wolfios.Packages(envFile)
	if err != nil && !errors.Is(err, wolfios.ErrNoPackages) {
		return nil, err
	}

	return packages, nil
}

// Pinned returns the commit talemu is built from, the head of the branch
// pinned in env.yaml when it was last moved, for a module that must build
// against the same one: the branch itself moves, so it names no one version.
func (*Talemu) Pinned() (string, error) {
	_, commit, err := workspace.PinnedCommit(envFile, setter)
	if err != nil {
		return "", err
	}

	return commit, nil
}

// WithCtr returns a Talemu running in ctr.
func (*Talemu) WithCtr(ctr *dagger.Container) *Talemu {
	return &Talemu{Ctr: ctr}
}

// WithExec runs talemu with args and returns the Talemu left after it.
func (m *Talemu) WithExec(args []string) *Talemu {
	return &Talemu{
		Ctr: m.Ctr.WithExec(args, dagger.ContainerWithExecOpts{UseEntrypoint: true}),
	}
}

// Terminal opens an interactive shell in the container.
func (m *Talemu) Terminal() *dagger.Container {
	return m.Ctr.WithShell([]string{"/bin/sh"})
}
