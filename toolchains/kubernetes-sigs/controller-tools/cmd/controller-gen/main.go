// Package main is a Dagger module for controller-gen, from the Wolfi package
// pinned in env.yaml, with a method per generator and per output rule.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	pathpkg "path"

	"dagger/controller-gen/internal/dagger"
	"dagger/controller-gen/internal/dagger/clients/wolfi"

	_ "embed"

	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/workspace"
	"github.com/khrisrichardson/khres/toolchains/wolfi-dev/os/pkg/wolfios"
)

const (
	// mount is where a source directory is mounted.
	mount = "/mnt"
	// bin is where the package installs controller-gen.
	bin = "/usr/bin/controller-gen"
)

// envFile pins the Wolfi package that provides controller-gen, which its setter names.
//
//go:embed env.yaml
var envFile []byte

// ControllerGen runs the controller-gen binary from controller-tools in a container.
type ControllerGen struct {
	// Ctr is the container whose entrypoint is controller-gen.
	Ctr *dagger.Container
}

// New returns a ControllerGen from Wolfi's controller-gen package, at the
// version pinned in env.yaml, on the pinned Wolfi image, and, when source is
// given, mounts it with the working directory set to path inside it: the root
// of the Go module to scan.
func New(
	// The source directory, usually the repository root.
	// +optional
	source *dagger.Directory,
	// Directory inside source to run from: the Go module to scan.
	// +optional
	// +default="."
	path string,
) (*ControllerGen, error) {
	packages, err := wolfios.Packages(envFile)
	if err != nil {
		return nil, err
	}

	ctr := wolfi.New().Container(wolfi.WolfiContainerOpts{Packages: packages}).
		WithEntrypoint([]string{bin})
	if source != nil {
		ctr = ctr.WithMountedDirectory(mount, source).WithWorkdir(pathpkg.Join(mount, path))
	}

	return &ControllerGen{Ctr: ctr}, nil
}

// Pinned returns the version of controller-gen pinned in env.yaml, for a
// module that must build against the same one.
func (*ControllerGen) Pinned() (string, error) {
	pinned, err := workspace.Pinned(envFile, wolfios.Setter("controller-gen"))
	if err != nil {
		return "", err
	}

	return pinned, nil
}

// WithCtr returns a ControllerGen running in ctr.
func (*ControllerGen) WithCtr(ctr *dagger.Container) *ControllerGen {
	return &ControllerGen{Ctr: ctr}
}

// WithExec runs controller-gen with the given arguments.
func (m *ControllerGen) WithExec(args []string) *ControllerGen {
	return &ControllerGen{
		Ctr: m.Ctr.WithExec(args, dagger.ContainerWithExecOpts{UseEntrypoint: true}),
	}
}

// Terminal opens an interactive /bin/sh in the container.
func (m *ControllerGen) Terminal() *dagger.Container {
	return m.Ctr.WithShell([]string{"/bin/sh"})
}
