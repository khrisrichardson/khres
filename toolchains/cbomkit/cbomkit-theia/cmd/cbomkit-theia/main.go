// Package main is a Dagger module for cbomkit-theia, which finds the
// certificates, keys and cryptographic configuration in a container image or
// directory and adds them to a CBOM, built from source at the commit of the tag
// pinned in env.yaml, with one method per subcommand.
//
// It builds cbomkit-theia from
// https://github.com/cbomkit/cbomkit-theia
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

	"dagger/cbomkit-theia/internal/dagger"
	gotool "dagger/cbomkit-theia/internal/dagger/clients/golang"
	"dagger/cbomkit-theia/internal/dagger/clients/wolfi"
)

//go:embed env.yaml
var envFile []byte

const (
	// repo is the git repository cbomkit-theia is built from.
	repo = "https://github.com/cbomkit/cbomkit-theia"
	// setter is the setter of the tag of repo to build, and of the commit it
	// names, tag@sha1:<hex>, in env.yaml.
	setter = "https://github.com/cbomkit/cbomkit-theia.git"
	// module is the directory of repo whose go.mod cbomkit-theia is built in.
	module = "."
	// pkg is the main package of cbomkit-theia, relative to module.
	pkg = "."
	// bin is where cbomkit-theia is installed.
	bin = "/usr/local/bin/cbomkit-theia"
	// mount is where a source directory is mounted.
	mount = "/mnt"
)

// CbomkitTheia runs cbomkit-theia in a container.
type CbomkitTheia struct {
	// The container with cbomkit-theia as its entrypoint.
	Ctr *dagger.Container
}

// New builds cbomkit-theia at the tag pinned in env.yaml, with source
// mounted at /mnt as the working directory when given.
func New(
	// A directory for cbomkit-theia to work in.
	// +optional
	source *dagger.Directory,
) (*CbomkitTheia, error) {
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
		WithExec([]string{"-o", "/out/cbomkit-theia", pkg}).
		Container().
		File("/out/cbomkit-theia")

	ctr := wolfi.New().Container(wolfi.WolfiContainerOpts{Packages: packages}).
		WithFile(bin, file).
		WithEntrypoint([]string{bin})
	if source != nil {
		ctr = ctr.WithMountedDirectory(mount, source).WithWorkdir(mount)
	}

	return &CbomkitTheia{Ctr: ctr}, nil
}

// Binary returns cbomkit-theia itself, for another module to install in its own
// container.
func (m *CbomkitTheia) Binary() *dagger.File {
	return m.Ctr.File(bin)
}

// wolfiPackages returns the Wolfi packages env.yaml pins, as apk add takes them:
// those cbomkit-theia runs with, such as git for a CLI that reads a repository's
// history, and none when it pins none.
func wolfiPackages() ([]string, error) {
	packages, err := wolfios.Packages(envFile)
	if err != nil && !errors.Is(err, wolfios.ErrNoPackages) {
		return nil, err
	}

	return packages, nil
}

// Pinned returns the tag of cbomkit-theia pinned in env.yaml, for a
// module that must build against the same one.
func (*CbomkitTheia) Pinned() (string, error) {
	tag, _, err := workspace.PinnedCommit(envFile, setter)
	if err != nil {
		return "", err
	}

	return tag, nil
}

// WithCtr returns a CbomkitTheia running in ctr.
func (*CbomkitTheia) WithCtr(ctr *dagger.Container) *CbomkitTheia {
	return &CbomkitTheia{Ctr: ctr}
}

// WithExec runs cbomkit-theia with args and returns the CbomkitTheia left after it.
func (m *CbomkitTheia) WithExec(args []string) *CbomkitTheia {
	return &CbomkitTheia{
		Ctr: m.Ctr.WithExec(args, dagger.ContainerWithExecOpts{UseEntrypoint: true}),
	}
}

// Terminal opens an interactive shell in the container.
func (m *CbomkitTheia) Terminal() *dagger.Container {
	return m.Ctr.WithShell([]string{"/bin/sh"})
}
