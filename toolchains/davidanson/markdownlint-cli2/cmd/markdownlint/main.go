// Package main is a Dagger module for markdownlint-cli2, the Markdown linter,
// from the npm package markdownlint-cli2 pinned in env.yaml.
//
// It installs markdownlint-cli2 from the npm package markdownlint-cli2, at the
// version pinned in env.yaml, through the npm module: with npm ci from the
// package.json and package-lock.json beside env.yaml, which lock every package
// by its integrity hash, and only once each package's npm registry signature
// verifies. The Lock generator writes the two files for every npm package
// env.yaml pins, and its stale check fails when a pin moves and they do not.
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

	"dagger/markdownlint/internal/dagger"
	"dagger/markdownlint/internal/dagger/clients/npm"
)

//go:embed env.yaml
var envFile []byte

const (
	// setter is the setter of the version of markdownlint-cli2 in env.yaml.
	setter = "https://www.npmjs.com/package/markdownlint-cli2"
	// bin is the executable markdownlint-cli2 provides, which the npm module runs.
	bin = "markdownlint-cli2"
	// mount is where the source directory is mounted.
	mount = "/mnt"
)

// Markdownlint runs markdownlint-cli2 against a source directory.
type Markdownlint struct {
	// +private
	Source *dagger.Directory

	// +private
	Path string

	// +private
	Args []string
}

// New returns a Markdownlint that runs markdownlint-cli2 with args, with source, when given,
// mounted and the working directory set to path inside it. It does no work:
// the methods install markdownlint-cli2 from this module's lockfile when they run, so
// Lock can write a lockfile that is missing or stale.
func New(
	// The source directory, usually the repository root.
	// +optional
	source *dagger.Directory,
	// Directory inside source to run from.
	// +optional
	// +default="."
	path string,
	// Arguments to markdownlint-cli2.
	// +optional
	args []string,
) *Markdownlint {
	return &Markdownlint{Source: source, Path: path, Args: args}
}

// container installs the npm packages env.yaml pins from this module's
// lockfile, with markdownlint-cli2 as its entrypoint, and mounts the source, if any, with
// the working directory set to the path inside it.
func (m *Markdownlint) container() *dagger.Container {
	// A lockfile for other pins fails the install, naming the generator that
	// rewrites it.
	ctr := npm.New().Install(core.NewCurrentModule().Source(), bin)
	if m.Source != nil {
		ctr = ctr.WithMountedDirectory(mount, m.Source).WithWorkdir(pathpkg.Join(mount, m.Path))
	}

	return ctr
}

// Pinned returns the version of markdownlint-cli2 pinned in env.yaml, for a
// module that must build against the same one.
func (*Markdownlint) Pinned() (string, error) {
	return workspace.Pinned(envFile, setter)
}

// overridesFile is the overrides.json beside env.yaml, which Overrides writes
// and Lock reads.
const overridesFile = "overrides.json"

// lockFiles is what Lock writes, package.json and package-lock.json, which it
// derives from env.yaml, overrides.json and the lock it wrote before rather
// than from the rest of the workspace.
var lockFiles = workspace.Files{
	Reads: []string{"**/" + overridesFile},
	Writes: []workspace.Output{{
		Kind:     workspace.Exclusive,
		InModule: true,
		Paths:    []string{"package.json", "package-lock.json"},
	}},
}

// Lock writes the lockfile for the npm packages env.yaml pins.
//
// It writes package.json and package-lock.json, which the methods install
// markdownlint-cli2 from, with the overrides in overrides.json.
//
// npm keeps every version the lock already holds that package.json still
// allows, so the lock follows env.yaml and overrides.json, not the registry,
// and its stale check fails only when a pin, or an override, moved and the
// lock did not.
// +generate
func (*Markdownlint) Lock(ctx context.Context, ws *dagger.Workspace) (*dagger.Changeset, error) {
	dir, err := workspace.ModuleDir(ctx)
	if err != nil {
		return nil, err
	}

	opts := npm.NpmPackageOpts{}

	src, overrides := lockFiles.Source(ws), pathpkg.Join(dir, overridesFile)
	if ok, err := src.Exists(ctx, overrides); err != nil {
		return nil, err
	} else if ok {
		opts.Overrides = src.File(overrides)
	}

	lock := pathpkg.Join(dir, "package-lock.json")
	if ok, err := src.Exists(ctx, lock); err != nil {
		return nil, err
	} else if ok {
		opts.Lock = src.File(lock)
	}

	env := core.NewCurrentModule().Source().File("env.yaml")

	return lockFiles.WithModuleDirectory(ctx, ws, npm.New().Package(env, opts))
}

// overridesFiles is what Overrides writes, overrides.json, which follows
// osv.dev rather than the workspace.
var overridesFiles = workspace.Files{
	Network: true,
	Writes: []workspace.Output{{
		Kind:     workspace.Exclusive,
		InModule: true,
		Paths:    []string{overridesFile},
	}},
}

// Overrides writes overrides.json, the fix of each vulnerable package version.
//
// For each version of a package in the lock npm resolves for the packages
// env.yaml pins that a known vulnerability affects, it writes the version that
// fixes it, which Lock writes into package.json.
//
// It asks osv.dev, so it runs only when asked to, as the weekly update does.
// +generate
func (*Markdownlint) Overrides(
	ctx context.Context, ws *dagger.Workspace,
) (*dagger.Changeset, error) {
	env := core.NewCurrentModule().Source().File("env.yaml")

	return overridesFiles.WithModuleFile(ctx, ws, overridesFile, npm.New().Overrides(env))
}

// Run runs markdownlint-cli2 with the configured arguments and returns its output; it
// fails when markdownlint-cli2 exits non-zero.
func (m *Markdownlint) Run(ctx context.Context) (string, error) {
	return m.container().
		WithExec(m.Args, dagger.ContainerWithExecOpts{UseEntrypoint: true}).
		Stdout(ctx)
}

// Check runs markdownlint-cli2 and fails when it exits non-zero.
func (m *Markdownlint) Check(ctx context.Context) error {
	_, err := m.Run(ctx)

	return workspace.Explain(err)
}

// Directory runs markdownlint-cli2 with the configured arguments and returns the source
// as markdownlint-cli2 left it.
func (m *Markdownlint) Directory() *dagger.Directory {
	return m.container().
		WithExec(m.Args, dagger.ContainerWithExecOpts{UseEntrypoint: true}).
		Directory(mount)
}

// Terminal opens an interactive shell where markdownlint-cli2 would run.
func (m *Markdownlint) Terminal() *dagger.Container {
	return m.container().WithShell([]string{"/bin/sh"})
}
