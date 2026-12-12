// Package main is a Dagger module for buf, which lints, formats and generates
// Protocol Buffers and detects breaking changes, from the Wolfi package buf
// pinned in env.yaml, with one method per subcommand.
//
// It installs buf from Wolfi's buf package, at the version pinned in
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

	"dagger/buf/internal/dagger"
	"dagger/buf/internal/dagger/clients/wolfi"
)

//go:embed env.yaml
var envFile []byte

const (
	// setter is the setter of the version of buf, the Wolfi package that
	// provides buf, in env.yaml.
	setter = "https://packages.wolfi.dev/os?name=buf"
	// bin is where the package installs buf.
	bin = "/usr/bin/buf"
	// mount is where a source directory is mounted.
	mount = "/mnt"
)

// Buf runs buf in a container.
type Buf struct {
	// The container with buf as its entrypoint.
	Ctr *dagger.Container
}

// New installs buf at the version pinned in env.yaml, with source
// mounted at /mnt as the working directory when given.
func New(
	// A directory for buf to work in.
	// +optional
	source *dagger.Directory,
) (*Buf, error) {
	packages, err := wolfiPackages()
	if err != nil {
		return nil, err
	}

	ctr := wolfi.New().Container(wolfi.WolfiContainerOpts{Packages: packages}).
		WithEntrypoint([]string{bin})
	if source != nil {
		ctr = ctr.WithMountedDirectory(mount, source).WithWorkdir(mount)
	}

	return &Buf{Ctr: ctr}, nil
}

// Binary returns buf itself, for another module to install in its own
// container.
func (m *Buf) Binary() *dagger.File {
	return m.Ctr.File(bin)
}

// wolfiPackages returns the Wolfi packages env.yaml pins, as apk add takes them:
// buf, which provides buf, and any others buf runs with, such as git
// for a CLI that reads a repository's history.
func wolfiPackages() ([]string, error) {
	return wolfios.Packages(envFile)
}

// Pinned returns the version of buf pinned in env.yaml, for a
// module that must build against the same one.
func (*Buf) Pinned() (string, error) {
	return workspace.Pinned(envFile, setter)
}

// WithCtr returns a Buf running in ctr.
func (*Buf) WithCtr(ctr *dagger.Container) *Buf {
	return &Buf{Ctr: ctr}
}

// WithExec runs buf with args and returns the Buf left after it.
func (m *Buf) WithExec(args []string) *Buf {
	return &Buf{
		Ctr: m.Ctr.WithExec(args, dagger.ContainerWithExecOpts{UseEntrypoint: true}),
	}
}

// Terminal opens an interactive shell in the container.
func (m *Buf) Terminal() *dagger.Container {
	return m.Ctr.WithShell([]string{"/bin/sh"})
}
