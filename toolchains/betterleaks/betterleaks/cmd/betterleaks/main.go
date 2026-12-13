// Package main is a Dagger module for betterleaks, which finds secrets in code
// and Git history, built from source at the commit of the tag pinned in
// env.yaml, with one method per subcommand.
//
// It builds betterleaks from
// https://github.com/betterleaks/betterleaks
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

	"dagger/betterleaks/internal/dagger"
	gotool "dagger/betterleaks/internal/dagger/clients/golang"
	"dagger/betterleaks/internal/dagger/clients/wolfi"
)

//go:embed env.yaml
var envFile []byte

const (
	// repo is the git repository betterleaks is built from.
	repo = "https://github.com/betterleaks/betterleaks"
	// setter is the setter of the tag of repo to build, and of the commit it
	// names, tag@sha1:<hex>, in env.yaml.
	setter = "https://github.com/betterleaks/betterleaks.git"
	// module is the directory of repo whose go.mod betterleaks is built in.
	module = "."
	// pkg is the main package of betterleaks, relative to module.
	pkg = "."
	// bin is where betterleaks is installed.
	bin = "/usr/local/bin/betterleaks"
	// mount is where a source directory is mounted.
	mount = "/mnt"
)

// Betterleaks runs betterleaks in a container.
type Betterleaks struct {
	// The container with betterleaks as its entrypoint.
	Ctr *dagger.Container
}

// New builds betterleaks at the tag pinned in env.yaml, with source
// mounted at /mnt as the working directory when given.
func New(
	// A directory for betterleaks to work in.
	// +optional
	source *dagger.Directory,
) (*Betterleaks, error) {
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
		WithExec([]string{"-o", "/out/betterleaks", pkg}).
		Container().
		File("/out/betterleaks")

	ctr := wolfi.New().Container(wolfi.WolfiContainerOpts{Packages: packages}).
		WithFile(bin, file).
		WithEntrypoint([]string{bin})
	if source != nil {
		ctr = ctr.WithMountedDirectory(mount, source).WithWorkdir(mount)
	}

	return &Betterleaks{Ctr: ctr}, nil
}

// Binary returns betterleaks itself, for another module to install in its own
// container.
func (m *Betterleaks) Binary() *dagger.File {
	return m.Ctr.File(bin)
}

// wolfiPackages returns the Wolfi packages env.yaml pins, as apk add takes them:
// those betterleaks runs with, such as git for a CLI that reads a repository's
// history, and none when it pins none.
func wolfiPackages() ([]string, error) {
	packages, err := wolfios.Packages(envFile)
	if err != nil && !errors.Is(err, wolfios.ErrNoPackages) {
		return nil, err
	}

	return packages, nil
}

// Pinned returns the tag of betterleaks pinned in env.yaml, for a
// module that must build against the same one.
func (*Betterleaks) Pinned() (string, error) {
	tag, _, err := workspace.PinnedCommit(envFile, setter)
	if err != nil {
		return "", err
	}

	return tag, nil
}

// WithCtr returns a Betterleaks running in ctr.
func (*Betterleaks) WithCtr(ctr *dagger.Container) *Betterleaks {
	return &Betterleaks{Ctr: ctr}
}

// WithExec runs betterleaks with args and returns the Betterleaks left after it.
func (m *Betterleaks) WithExec(args []string) *Betterleaks {
	return &Betterleaks{
		Ctr: m.Ctr.WithExec(args, dagger.ContainerWithExecOpts{UseEntrypoint: true}),
	}
}

// Terminal opens an interactive shell in the container.
func (m *Betterleaks) Terminal() *dagger.Container {
	return m.Ctr.WithShell([]string{"/bin/sh"})
}
