// Package main is a Dagger module for talosctl, the Talos Linux CLI, built from
// source at the commit of the tag pinned in env.yaml, with one method per
// subcommand.
//
// It builds talosctl from
// https://github.com/siderolabs/talos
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

	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/toolchain"
	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/workspace"
	"github.com/khrisrichardson/khres/toolchains/wolfi-dev/os/pkg/wolfios"

	"dagger.io/dagger/core"

	"dagger/talosctl/internal/dagger"
	gotool "dagger/talosctl/internal/dagger/clients/golang"
	"dagger/talosctl/internal/dagger/clients/wolfi"
)

//go:embed env.yaml
var envFile []byte

const (
	// repo is the git repository talosctl is built from.
	repo = "https://github.com/siderolabs/talos"
	// setter is the setter of the tag of repo to build, and of the commit it
	// names, tag@sha1:<hex>, in env.yaml.
	setter = "https://github.com/siderolabs/talos.git"
	// module is the directory of repo whose go.mod talosctl is built in.
	module = "."
	// pkg is the main package of talosctl, relative to module.
	pkg = "./cmd/talosctl"
	// bin is where talosctl is installed.
	bin = "/usr/local/bin/talosctl"
	// mount is where a source directory is mounted.
	mount = "/mnt"
)

// Talosctl runs talosctl in a container.
type Talosctl struct {
	// The container with talosctl as its entrypoint.
	Ctr *dagger.Container
}

// New builds talosctl at the tag pinned in env.yaml, with source
// mounted at /mnt as the working directory when given.
func New(
	// A directory for talosctl to work in.
	// +optional
	source *dagger.Directory,
) (*Talosctl, error) {
	packages, err := wolfiPackages()
	if err != nil {
		return nil, err
	}

	tag, commit, err := workspace.PinnedCommit(envFile, setter)
	if err != nil {
		return nil, err
	}

	// The commit, not the tag: a tag can be moved, and the git pin transformer
	// writes the commit a moved tag names, so the move shows in review.
	src := core.Git(repo).Commit(commit).Tree()
	// What the project's own build writes for its code to embed, from
	// toolchain.yaml.
	src = src.WithNewFile("pkg/machinery/gendata/data/sha",
		toolchain.SourceFile("{commit:8}", tag, commit))
	src = src.WithNewFile("pkg/machinery/gendata/data/tag",
		toolchain.SourceFile("{tag}", tag, commit))
	src = src.WithNewFile("pkg/machinery/gendata/data/username",
		toolchain.SourceFile("siderolabs", tag, commit))
	build := gotool.New(gotool.GolangOpts{Source: src}).WithWorkDir(module).Ctr()
	// The least version of each Go module the build takes, from toolchain.yaml:
	// such as the release that fixes a known vulnerability the pinned go.mod
	// still requires.
	build = build.WithExec([]string{
		"go", "get",
		"golang.org/x/net@v0.64.0",
	})
	file := build.
		WithExec([]string{"go", "build", "-o", "/out/talosctl", pkg}).
		File("/out/talosctl")

	ctr := wolfi.New().Container(wolfi.WolfiContainerOpts{Packages: packages}).
		WithFile(bin, file).
		WithEntrypoint([]string{bin})
	if source != nil {
		ctr = ctr.WithMountedDirectory(mount, source).WithWorkdir(mount)
	}

	return &Talosctl{Ctr: ctr}, nil
}

// Binary returns talosctl itself, for another module to install in its own
// container.
func (m *Talosctl) Binary() *dagger.File {
	return m.Ctr.File(bin)
}

// wolfiPackages returns the Wolfi packages env.yaml pins, as apk add takes them:
// those talosctl runs with, such as git for a CLI that reads a repository's
// history, and none when it pins none.
func wolfiPackages() ([]string, error) {
	packages, err := wolfios.Packages(envFile)
	if err != nil && !errors.Is(err, wolfios.ErrNoPackages) {
		return nil, err
	}

	return packages, nil
}

// Pinned returns the tag of talosctl pinned in env.yaml, for a
// module that must build against the same one.
func (*Talosctl) Pinned() (string, error) {
	tag, _, err := workspace.PinnedCommit(envFile, setter)
	if err != nil {
		return "", err
	}

	return tag, nil
}

// WithCtr returns a Talosctl running in ctr.
func (*Talosctl) WithCtr(ctr *dagger.Container) *Talosctl {
	return &Talosctl{Ctr: ctr}
}

// WithExec runs talosctl with args and returns the Talosctl left after it.
func (m *Talosctl) WithExec(args []string) *Talosctl {
	return &Talosctl{
		Ctr: m.Ctr.WithExec(args, dagger.ContainerWithExecOpts{UseEntrypoint: true}),
	}
}

// Terminal opens an interactive shell in the container.
func (m *Talosctl) Terminal() *dagger.Container {
	return m.Ctr.WithShell([]string{"/bin/sh"})
}
