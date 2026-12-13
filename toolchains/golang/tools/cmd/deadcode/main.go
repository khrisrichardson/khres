// Package main is a Dagger module for deadcode, built from source at the commit
// of the tag pinned in env.yaml.
//
// It builds deadcode from
// https://github.com/golang/tools
// at the commit of the tag pinned in env.yaml, with this repository's own Go
// toolchain.
// deadcode reads Go code, so it runs in this repository's Go toolchain, with the source
// mounted, and nothing but dagger is needed on the host.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// dagger-generate/toolchains writes this file from templates/flag.go.tmpl in
// toolchains/dagger/dagger/cmd/generate; edit the template, not this file.

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"strings"

	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/workspace"
	"github.com/khrisrichardson/khres/toolchains/wolfi-dev/os/pkg/wolfios"

	"dagger.io/dagger/core"

	"dagger/deadcode/internal/dagger"
	gotool "dagger/deadcode/internal/dagger/clients/golang"
	"dagger/deadcode/internal/dagger/clients/wolfi"
)

//go:embed env.yaml
var envFile []byte

const (
	// repo is the git repository deadcode is built from.
	repo = "https://github.com/golang/tools"
	// setter is the setter of the tag of repo to build, and of the commit it
	// names, tag@sha1:<hex>, in env.yaml.
	setter = "https://github.com/golang/tools.git"
	// module is the directory of repo whose go.mod deadcode is built in.
	module = "."
	// pkg is the main package of deadcode, relative to module.
	pkg = "./cmd/deadcode"
	// bin is where deadcode is installed.
	bin = "/usr/local/bin/deadcode"
	// mount is where the source directory is mounted.
	mount = "/mnt"
)

// Deadcode runs deadcode against a source directory.
type Deadcode struct {
	// The container with deadcode as its entrypoint.
	Ctr *dagger.Container

	// +private
	Args []string
}

// New builds deadcode at the tag pinned in env.yaml and, when
// source is given, mounts it with the working directory set to path inside it.
func New(
	// The source directory, usually the repository root.
	// +optional
	source *dagger.Directory,
	// Directory inside source to run from.
	// +optional
	// +default="."
	path string,
	// Arguments to deadcode.
	// +optional
	// +default=["-test","./..."]
	args []string,
) (*Deadcode, error) {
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
		WithExec([]string{"-o", "/out/deadcode", pkg}).
		Container().
		File("/out/deadcode")

	ctr := wolfi.New().Container(wolfi.WolfiContainerOpts{Packages: packages}).
		WithFile(bin, file).
		WithEntrypoint([]string{bin})
	// deadcode reads Go code, so it runs in the Go toolchain, which mounts source
	// at mount, with the Go module and build caches.
	ctr = gotool.New(gotool.GolangOpts{Source: source}).WithWorkDir(path).Ctr().
		WithFile(bin, ctr.File(bin)).
		WithEntrypoint([]string{bin})

	return &Deadcode{Ctr: ctr, Args: args}, nil
}

// Binary returns deadcode itself, for another module to install in its own
// container.
func (m *Deadcode) Binary() *dagger.File {
	return m.Ctr.File(bin)
}

// wolfiPackages returns the Wolfi packages env.yaml pins, as apk add takes them:
// those deadcode runs with, such as git for a CLI that reads a repository's
// history, and none when it pins none.
func wolfiPackages() ([]string, error) {
	packages, err := wolfios.Packages(envFile)
	if err != nil && !errors.Is(err, wolfios.ErrNoPackages) {
		return nil, err
	}

	return packages, nil
}

// Pinned returns the tag of deadcode pinned in env.yaml, for a
// module that must build against the same one.
func (*Deadcode) Pinned() (string, error) {
	tag, _, err := workspace.PinnedCommit(envFile, setter)
	if err != nil {
		return "", err
	}

	return tag, nil
}

// WithCtr returns a Deadcode running in ctr with the same arguments, such as
// one with an environment variable set.
func (m *Deadcode) WithCtr(ctr *dagger.Container) *Deadcode {
	return &Deadcode{Ctr: ctr, Args: m.Args}
}

// Run runs deadcode with the configured arguments and returns its output; it
// fails when deadcode exits non-zero.
func (m *Deadcode) Run(ctx context.Context) (string, error) {
	return m.Ctr.
		WithExec(m.Args, dagger.ContainerWithExecOpts{UseEntrypoint: true}).
		Stdout(ctx)
}

// Check runs deadcode and fails when it prints anything, since deadcode exits
// zero even when it has findings.
func (m *Deadcode) Check(ctx context.Context) error {
	out, err := m.Run(ctx)
	if err != nil {
		return workspace.Explain(err)
	}

	if strings.TrimSpace(out) != "" {
		return fmt.Errorf("deadcode found issues:\n%s", out)
	}

	return nil
}

// Directory runs deadcode with the configured arguments and returns the source
// as deadcode left it.
func (m *Deadcode) Directory() *dagger.Directory {
	return m.Ctr.
		WithExec(m.Args, dagger.ContainerWithExecOpts{UseEntrypoint: true}).
		Directory(mount)
}

// Terminal opens an interactive shell where deadcode would run.
func (m *Deadcode) Terminal() *dagger.Container {
	return m.Ctr.WithShell([]string{"/bin/sh"})
}
