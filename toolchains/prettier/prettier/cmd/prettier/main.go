// Package main is a Dagger module for prettier, the code formatter, from the
// npm package prettier pinned in env.yaml.
//
// It installs prettier from the npm package prettier, at the version pinned in
// env.yaml, through the npm module: with npm ci from the package.json and
// package-lock.json beside env.yaml, which lock every package by its integrity
// hash, and only once each package's npm registry signature verifies. The Lock
// generator writes the two files for every npm package env.yaml pins, and its
// stale check fails when a pin moves and they do not.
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
	pathpkg "path"

	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/workspace"

	"dagger.io/dagger/core"

	"dagger/prettier/internal/dagger"
	"dagger/prettier/internal/dagger/clients/npm"
)

//go:embed env.yaml
var envFile []byte

const (
	// setter is the setter of the version of prettier in env.yaml.
	setter = "https://www.npmjs.com/package/prettier"
	// bin is the executable prettier provides, which the npm module runs.
	bin = "prettier"
	// mount is where the source directory is mounted.
	mount = "/mnt"
)

// Prettier runs prettier against a source directory.
type Prettier struct {
	// +private
	Source *dagger.Directory

	// +private
	Path string

	// +private
	Args []string
}

// New returns a Prettier that runs prettier with args, with source, when given,
// mounted and the working directory set to path inside it. It does no work:
// the methods install prettier from this module's lockfile when they run, so
// Lock can write a lockfile that is missing or stale.
func New(
	// The source directory, usually the repository root.
	// +optional
	source *dagger.Directory,
	// Directory inside source to run from.
	// +optional
	// +default="."
	path string,
	// Arguments to prettier.
	// +optional
	args []string,
) *Prettier {
	return &Prettier{Source: source, Path: path, Args: args}
}

// container installs the npm packages env.yaml pins from this module's
// lockfile, with prettier as its entrypoint, and mounts the source, if any, with
// the working directory set to the path inside it.
func (m *Prettier) container() *dagger.Container {
	// A lockfile for other pins fails the install, naming the generator that
	// rewrites it.
	ctr := npm.New().Install(core.NewCurrentModule().Source(), bin)
	if m.Source != nil {
		ctr = ctr.WithMountedDirectory(mount, m.Source).WithWorkdir(pathpkg.Join(mount, m.Path))
	}
	return ctr
}

// Pinned returns the version of prettier pinned in env.yaml, for a
// module that must build against the same one.
func (*Prettier) Pinned() (string, error) {
	return workspace.Pinned(envFile, setter)
}

// lockFiles is what Lock writes, package.json and package-lock.json, which it
// derives from env.yaml rather than from the workspace.
var lockFiles = workspace.Files{
	Writes: []workspace.Output{{
		Kind:     workspace.Exclusive,
		InModule: true,
		Paths:    []string{"package.json", "package-lock.json"},
	}},
}

// Lock writes the lockfile for the npm packages env.yaml pins.
//
// It writes package.json and package-lock.json, which the methods install
// prettier from.
//
// Its stale check fails when a pin in env.yaml moved and the lock did not.
// +generate
func (*Prettier) Lock(ctx context.Context, ws *dagger.Workspace) (*dagger.Changeset, error) {
	env := core.NewCurrentModule().Source().File("env.yaml")
	return lockFiles.WithModuleDirectory(ctx, ws, npm.New().Package(env))
}

// Run runs prettier with the configured arguments and returns its output; it
// fails when prettier exits non-zero.
func (m *Prettier) Run(ctx context.Context) (string, error) {
	return m.container().
		WithExec(m.Args, dagger.ContainerWithExecOpts{UseEntrypoint: true}).
		Stdout(ctx)
}

// Check runs prettier and fails when it exits non-zero.
func (m *Prettier) Check(ctx context.Context) error {
	_, err := m.Run(ctx)
	return workspace.Explain(err)
}

// Directory runs prettier with the configured arguments and returns the source
// as prettier left it.
func (m *Prettier) Directory() *dagger.Directory {
	return m.container().
		WithExec(m.Args, dagger.ContainerWithExecOpts{UseEntrypoint: true}).
		Directory(mount)
}

// Terminal opens an interactive shell where prettier would run.
func (m *Prettier) Terminal() *dagger.Container {
	return m.container().WithShell([]string{"/bin/sh"})
}
