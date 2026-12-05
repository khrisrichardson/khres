// Package main is a Dagger module for cosign, which signs and verifies
// container images, from the Wolfi package cosign-3 pinned in env.yaml, with
// one method per subcommand.
//
// It installs cosign from Wolfi's cosign-3 package, at the version pinned in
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

	"dagger/cosign/internal/dagger"
	"dagger/cosign/internal/dagger/clients/wolfi"
)

//go:embed env.yaml
var envFile []byte

const (
	// setter is the setter of the version of cosign-3, the Wolfi package that
	// provides cosign, in env.yaml.
	setter = "https://packages.wolfi.dev/os?name=cosign-3"
	// bin is where the package installs cosign.
	bin = "/usr/bin/cosign"
	// mount is where a source directory is mounted.
	mount = "/mnt"
)

// Cosign runs cosign in a container.
type Cosign struct {
	// The container with cosign as its entrypoint.
	Ctr *dagger.Container
}

// New installs cosign at the version pinned in env.yaml, with source
// mounted at /mnt as the working directory when given.
func New(
	// A directory for cosign to work in.
	// +optional
	source *dagger.Directory,
) (*Cosign, error) {
	packages, err := wolfiPackages()
	if err != nil {
		return nil, err
	}

	ctr := wolfi.New().Container(wolfi.WolfiContainerOpts{Packages: packages}).
		WithEntrypoint([]string{bin})
	if source != nil {
		ctr = ctr.WithMountedDirectory(mount, source).WithWorkdir(mount)
	}

	return &Cosign{Ctr: ctr}, nil
}

// Binary returns cosign itself, for another module to install in its own
// container.
func (m *Cosign) Binary() *dagger.File {
	return m.Ctr.File(bin)
}

// wolfiPackages returns the Wolfi packages env.yaml pins, as apk add takes them:
// cosign-3, which provides cosign, and any others cosign runs with, such as git
// for a CLI that reads a repository's history.
func wolfiPackages() ([]string, error) {
	return wolfios.Packages(envFile)
}

// Pinned returns the version of cosign pinned in env.yaml, for a
// module that must build against the same one.
func (*Cosign) Pinned() (string, error) {
	return workspace.Pinned(envFile, setter)
}

// WithCtr returns a Cosign running in ctr.
func (*Cosign) WithCtr(ctr *dagger.Container) *Cosign {
	return &Cosign{Ctr: ctr}
}

// WithExec runs cosign with args and returns the Cosign left after it.
func (m *Cosign) WithExec(args []string) *Cosign {
	return &Cosign{
		Ctr: m.Ctr.WithExec(args, dagger.ContainerWithExecOpts{UseEntrypoint: true}),
	}
}

// Terminal opens an interactive shell in the container.
func (m *Cosign) Terminal() *dagger.Container {
	return m.Ctr.WithShell([]string{"/bin/sh"})
}
