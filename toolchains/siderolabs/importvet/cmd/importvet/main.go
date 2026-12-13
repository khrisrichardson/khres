// Package main is a Dagger module for importvet, Sidero Labs' linter for the
// import paths a Go package may depend on, directly or transitively, built from
// source at the commit of the tag pinned in env.yaml.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	"fmt"

	"dagger.io/dagger/core"
	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/workspace"

	"dagger/importvet/internal/dagger"
	"dagger/importvet/internal/dagger/clients/deadcode"
	gotool "dagger/importvet/internal/dagger/clients/golang"

	_ "embed"
)

//go:embed env.yaml
var envFile []byte

const (
	// repo is the git repository importvet is built from.
	repo = "https://github.com/siderolabs/importvet"
	// setter is the setter env.yaml pins the tag of repo by, and the commit it
	// names, tag@sha1:<hex>.
	setter = repo + ".git"
	// bin is the importvet executable.
	bin = "/usr/local/bin/importvet"
)

// Importvet runs importvet on the Go image, since it loads packages with the
// go command.
type Importvet struct {
	// Ctr is the container whose entrypoint is importvet.
	Ctr *dagger.Container
}

// New returns an Importvet built from source at the tag env.yaml pins for its
// repository, with golang.org/x/tools raised to the tag golang/tools pins for
// deadcode, so the workspace pins x/tools once, and, when source is given, the
// source mounted with the working directory set to path inside it.
//
// The release requires x/tools v0.17.0, which no longer compiles with this
// workspace's Go. Once a release requires a version that does, the go get
// changes nothing and the pin can go.
//
// importvet records each package's imports as analysis facts that hold
// *types.Package pointers, which cannot be serialized. Its single-checker
// command keeps facts in memory, so it works; go vet -vettool, which serializes
// facts between packages, does not, and neither do importvet's own tests with
// this x/tools. So the binary runs directly.
func New(
	ctx context.Context,
	// The source directory, usually the repository root.
	// +optional
	source *dagger.Directory,
	// Directory inside source to run from: the Go module to check.
	// +optional
	// +default="."
	path string,
) (*Importvet, error) {
	_, commit, err := workspace.PinnedCommit(envFile, setter)
	if err != nil {
		return nil, err
	}

	tools, err := deadcode.New().Pinned(ctx)
	if err != nil {
		return nil, fmt.Errorf("the x/tools tag deadcode pins: %w", err)
	}

	// Built from the commit, not the tag, which can be moved. The raised
	// x/tools needs newer requirements of its own, which go mod tidy adds to
	// go.sum.
	raised := gotool.New(gotool.GolangOpts{Source: core.Git(repo).Commit(commit).Tree()}).
		Get().
		WithExec([]string{"golang.org/x/tools@" + tools}).
		Directory()
	src := gotool.New(gotool.GolangOpts{Source: raised}).
		Mod().
		Tidy().
		Directory()
	importvetBin := gotool.New(gotool.GolangOpts{Source: src}).
		Build().
		WithExec([]string{"-o", "/out/importvet", "./cmd/importvet"}).
		Container().
		File("/out/importvet")

	// The Go image itself: importvet runs the go command to load packages.
	g := gotool.New(gotool.GolangOpts{Source: source}).WithWorkDir(path)
	ctr := g.Ctr().
		WithFile(bin, importvetBin).
		WithEntrypoint([]string{bin})

	return &Importvet{Ctr: ctr}, nil
}

// Pinned returns the tag of importvet pinned in env.yaml, for a module that
// must build against the same one.
func (*Importvet) Pinned() (string, error) {
	pinned, _, err := workspace.PinnedCommit(envFile, setter)
	if err != nil {
		return "", err
	}

	return pinned, nil
}

// WithCtr returns an Importvet running in ctr.
func (*Importvet) WithCtr(ctr *dagger.Container) *Importvet {
	return &Importvet{Ctr: ctr}
}

// Run runs importvet on every package of the module and returns its output; it
// fails when importvet reports a denied import.
func (m *Importvet) Run(ctx context.Context) (string, error) {
	return m.Ctr.
		WithExec([]string{"./..."}, dagger.ContainerWithExecOpts{UseEntrypoint: true}).
		Stdout(ctx)
}

// Terminal opens an interactive shell where importvet would run.
func (m *Importvet) Terminal() *dagger.Container {
	return m.Ctr.WithShell([]string{"/bin/sh"})
}
