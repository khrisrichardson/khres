// Package main is a Dagger module for buf, which lints, formats and generates
// Protocol Buffers and detects breaking changes, built from source at the
// commit of the tag pinned in env.yaml, with one method per subcommand.
//
// It builds buf from
// https://github.com/bufbuild/buf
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

	"dagger/buf/internal/dagger"
	gotool "dagger/buf/internal/dagger/clients/golang"
	"dagger/buf/internal/dagger/clients/wolfi"
)

//go:embed env.yaml
var envFile []byte

const (
	// repo is the git repository buf is built from.
	repo = "https://github.com/bufbuild/buf"
	// setter is the setter of the tag of repo to build, and of the commit it
	// names, tag@sha1:<hex>, in env.yaml.
	setter = "https://github.com/bufbuild/buf.git"
	// module is the directory of repo whose go.mod buf is built in.
	module = "."
	// pkg is the main package of buf, relative to module.
	pkg = "./cmd/buf"
	// bin is where buf is installed.
	bin = "/usr/local/bin/buf"
	// mount is where a source directory is mounted.
	mount = "/mnt"
)

// Buf runs buf in a container.
type Buf struct {
	// The container with buf as its entrypoint.
	Ctr *dagger.Container
}

// New builds buf at the tag pinned in env.yaml, with source
// mounted at /mnt as the working directory when given.
func New(
	// A directory for buf to work in.
	// +optional
	source *dagger.Directory,
) (*Buf, error) {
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
		WithExec([]string{"-o", "/out/buf", pkg}).
		Container().
		File("/out/buf")

	ctr := wolfi.New().Container(wolfi.WolfiContainerOpts{Packages: packages}).
		WithFile(bin, file).
		WithEntrypoint([]string{bin})
	if source != nil {
		ctr = ctr.WithMountedDirectory(mount, source).WithWorkdir(mount)
	}

	return &Buf{Ctr: ctr}, nil
}

// Binary returns buf itself, for another module to install in its own
// container.
func (m *Buf) Binary() *dagger.File {
	return m.Ctr.File(bin)
}

// wolfiPackages returns the Wolfi packages env.yaml pins, as apk add takes them:
// those buf runs with, such as git for a CLI that reads a repository's
// history, and none when it pins none.
func wolfiPackages() ([]string, error) {
	packages, err := wolfios.Packages(envFile)
	if err != nil && !errors.Is(err, wolfios.ErrNoPackages) {
		return nil, err
	}
	return packages, nil
}

// Pinned returns the tag of buf pinned in env.yaml, for a
// module that must build against the same one.
func (*Buf) Pinned() (string, error) {
	tag, _, err := workspace.PinnedCommit(envFile, setter)
	if err != nil {
		return "", err
	}
	return tag, nil
}

// WithCtr returns a Buf running in ctr.
func (*Buf) WithCtr(ctr *dagger.Container) *Buf {
	return &Buf{Ctr: ctr}
}

// WithExec runs buf with args and returns the Buf left after it.
func (m *Buf) WithExec(args []string) *Buf {
	return &Buf{
		Ctr: m.Ctr.WithExec(args, dagger.ContainerWithExecOpts{UseEntrypoint: true}),
	}
}

// Terminal opens an interactive shell in the container.
func (m *Buf) Terminal() *dagger.Container {
	return m.Ctr.WithShell([]string{"/bin/sh"})
}
