// Package main is a Dagger module for reuse, which checks that every file says
// what license it is under, from the image its project publishes.
//
// It is written by hand: reuse is a Python program, so the tool generators, which
// write modules for Go CLIs and npm packages, cannot write it.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"dagger.io/dagger/core"

	"dagger/reuse/internal/dagger"
)

const (
	// image is reuse's repository, and the setter that pins it.
	image = "docker.io/fsfe/reuse"
	// bin is the reuse executable.
	bin = "reuse"
	// mount is where a source directory is mounted.
	mount = "/mnt"
)

// Reuse runs reuse in a container.
type Reuse struct {
	// The container with reuse as its entrypoint.
	Ctr *dagger.Container
}

// New returns reuse at the version pinned in env.yaml, with source mounted at /mnt
// as the working directory when given.
func New(
	// A directory for reuse to work in.
	// +optional
	source *dagger.Directory,
) (*Reuse, error) {
	ref, err := pinned(image)
	if err != nil {
		return nil, err
	}

	ctr := core.NewContainer().From(image + ":" + ref).WithEntrypoint([]string{bin})
	if source != nil {
		ctr = ctr.WithMountedDirectory(mount, source).WithWorkdir(mount)
	}

	return &Reuse{Ctr: ctr}, nil
}

// Pinned returns the version of reuse pinned in env.yaml.
func (*Reuse) Pinned() (string, error) {
	version, _, err := pinnedDigest(image)

	return version, err
}

// WithCtr returns a Reuse running in ctr.
func (*Reuse) WithCtr(ctr *dagger.Container) *Reuse {
	return &Reuse{Ctr: ctr}
}
