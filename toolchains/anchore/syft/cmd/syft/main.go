// Package main is a Dagger module for syft, which generates software bills of
// materials, from the Wolfi package syft pinned in env.yaml, with one method
// per subcommand.
//
// It installs syft from Wolfi's syft package, at the version pinned in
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

	"dagger/syft/internal/dagger"
	"dagger/syft/internal/dagger/clients/wolfi"
)

//go:embed env.yaml
var envFile []byte

const (
	// setter is the setter of the version of syft, the Wolfi package that
	// provides syft, in env.yaml.
	setter = "https://packages.wolfi.dev/os?name=syft"
	// bin is where the package installs syft.
	bin = "/usr/bin/syft"
	// mount is where a source directory is mounted.
	mount = "/mnt"
)

// Syft runs syft in a container.
type Syft struct {
	// The container with syft as its entrypoint.
	Ctr *dagger.Container
}

// New installs syft at the version pinned in env.yaml, with source
// mounted at /mnt as the working directory when given.
func New(
	// A directory for syft to work in.
	// +optional
	source *dagger.Directory,
) (*Syft, error) {
	packages, err := wolfiPackages()
	if err != nil {
		return nil, err
	}

	ctr := wolfi.New().Container(wolfi.WolfiContainerOpts{Packages: packages}).
		WithEntrypoint([]string{bin})
	// The environment toolchain.yaml gives syft.
	ctr = ctr.WithEnvVariable("SYFT_CHECK_FOR_APP_UPDATE", "false")
	if source != nil {
		ctr = ctr.WithMountedDirectory(mount, source).WithWorkdir(mount)
	}

	return &Syft{Ctr: ctr}, nil
}

// Binary returns syft itself, for another module to install in its own
// container.
func (m *Syft) Binary() *dagger.File {
	return m.Ctr.File(bin)
}

// wolfiPackages returns the Wolfi packages env.yaml pins, as apk add takes them:
// syft, which provides syft, and any others syft runs with, such as git
// for a CLI that reads a repository's history.
func wolfiPackages() ([]string, error) {
	return wolfios.Packages(envFile)
}

// Pinned returns the version of syft pinned in env.yaml, for a
// module that must build against the same one.
func (*Syft) Pinned() (string, error) {
	return workspace.Pinned(envFile, setter)
}

// WithCtr returns a Syft running in ctr.
func (*Syft) WithCtr(ctr *dagger.Container) *Syft {
	return &Syft{Ctr: ctr}
}

// WithExec runs syft with args and returns the Syft left after it.
func (m *Syft) WithExec(args []string) *Syft {
	return &Syft{
		Ctr: m.Ctr.WithExec(args, dagger.ContainerWithExecOpts{UseEntrypoint: true}),
	}
}

// Terminal opens an interactive shell in the container.
func (m *Syft) Terminal() *dagger.Container {
	return m.Ctr.WithShell([]string{"/bin/sh"})
}
