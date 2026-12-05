// Package main is a Dagger module for grype, from the Wolfi package grype
// pinned in env.yaml, with one method per subcommand.
//
// It installs grype from Wolfi's grype package, at the version pinned in
// env.yaml.
// It runs in the pinned Wolfi image, so nothing but dagger is needed on the
// host. Bindings regenerates commands.gen.go for that version.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// dagger-generate/toolchains writes this file from templates/main.go.tmpl in
// toolchains/dagger/dagger/cmd/generate; edit the template, not this file.

import (
	_ "embed"

	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/workspace"
	"github.com/khrisrichardson/khres/toolchains/wolfi-dev/os/pkg/wolfios"

	"dagger/grype/internal/dagger"
	"dagger/grype/internal/dagger/clients/wolfi"
)

//go:embed env.yaml
var envFile []byte

const (
	// setter is the setter of the version of grype, the Wolfi package that
	// provides grype, in env.yaml.
	setter = "https://packages.wolfi.dev/os?name=grype"
	// bin is where the package installs grype.
	bin = "/usr/bin/grype"
	// mount is where a source directory is mounted.
	mount = "/mnt"
)

// Grype runs grype in a container.
type Grype struct {
	// The container with grype as its entrypoint.
	Ctr *dagger.Container
}

// New installs grype at the version pinned in env.yaml, with source
// mounted at /mnt as the working directory when given.
func New(
	// A directory for grype to work in.
	// +optional
	source *dagger.Directory,
) (*Grype, error) {
	packages, err := wolfiPackages()
	if err != nil {
		return nil, err
	}

	ctr := wolfi.New().Container(wolfi.WolfiContainerOpts{Packages: packages}).
		WithEntrypoint([]string{bin})
	// The environment toolchain.yaml gives grype.
	ctr = ctr.WithEnvVariable("GRYPE_CHECK_FOR_APP_UPDATE", "false")
	if source != nil {
		ctr = ctr.WithMountedDirectory(mount, source).WithWorkdir(mount)
	}

	return &Grype{Ctr: ctr}, nil
}

// Binary returns grype itself, for another module to install in its own
// container.
func (m *Grype) Binary() *dagger.File {
	return m.Ctr.File(bin)
}

// wolfiPackages returns the Wolfi packages env.yaml pins, as apk add takes them:
// grype, which provides grype, and any others grype runs with, such as git
// for a CLI that reads a repository's history.
func wolfiPackages() ([]string, error) {
	return wolfios.Packages(envFile)
}

// Pinned returns the version of grype pinned in env.yaml, for a
// module that must build against the same one.
func (*Grype) Pinned() (string, error) {
	return workspace.Pinned(envFile, setter)
}

// WithCtr returns a Grype running in ctr.
func (*Grype) WithCtr(ctr *dagger.Container) *Grype {
	return &Grype{Ctr: ctr}
}

// WithExec runs grype with args and returns the Grype left after it.
func (m *Grype) WithExec(args []string) *Grype {
	return &Grype{
		Ctr: m.Ctr.WithExec(args, dagger.ContainerWithExecOpts{UseEntrypoint: true}),
	}
}

// Terminal opens an interactive shell in the container.
func (m *Grype) Terminal() *dagger.Container {
	return m.Ctr.WithShell([]string{"/bin/sh"})
}
