// Package main is a Dagger module for zizmor, the security auditor of GitHub
// Actions, from the Wolfi package zizmor pinned in env.yaml.
//
// It is written by hand: zizmor is a Rust program, so the tool generators, which
// write modules for Go CLIs and npm packages, cannot write it.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"dagger/zizmor/internal/dagger"
	"dagger/zizmor/internal/dagger/clients/wolfi"
)

const (
	// setter is the setter env.yaml pins the package by.
	setter = "https://packages.wolfi.dev/os?name=zizmor"
	// bin is the zizmor executable.
	bin = "/usr/bin/zizmor"
	// mount is where a source directory is mounted.
	mount = "/mnt"
)

// Zizmor runs zizmor in a container.
type Zizmor struct {
	// The container with zizmor as its entrypoint.
	Ctr *dagger.Container
}

// New installs zizmor at the version pinned in env.yaml, with source mounted at
// /mnt as the working directory when given.
func New(
	// A directory for zizmor to work in.
	// +optional
	source *dagger.Directory,
) *Zizmor {
	ctr := wolfi.New().Container(wolfi.WolfiContainerOpts{
		Packages: wolfiPackages, Lock: wolfiLock(),
	}).WithEntrypoint([]string{bin})
	if source != nil {
		ctr = ctr.WithMountedDirectory(mount, source).WithWorkdir(mount)
	}

	return &Zizmor{Ctr: ctr}
}

// Pinned returns the version of zizmor pinned in env.yaml.
func (*Zizmor) Pinned() (string, error) {
	return pinned(setter)
}

// WithCtr returns a Zizmor running in ctr.
func (*Zizmor) WithCtr(ctr *dagger.Container) *Zizmor {
	return &Zizmor{Ctr: ctr}
}
