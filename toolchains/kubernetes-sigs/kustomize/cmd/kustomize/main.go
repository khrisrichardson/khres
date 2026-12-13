// Package main is a Dagger module for kustomize, from the Wolfi package pinned
// in env.yaml, with one method per subcommand.
//
// It installs kustomize from Wolfi's kustomize package, at the version pinned in
// env.yaml, on the pinned Wolfi image, like every other toolchain here. The KRM
// functions of this repository are built and packaged by its KrmFunction.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	pathpkg "path"

	_ "embed"

	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/workspace"
	"github.com/khrisrichardson/khres/toolchains/wolfi-dev/os/pkg/wolfios"

	"dagger/kustomize/internal/dagger"
	"dagger/kustomize/internal/dagger/clients/wolfi"
)

// envFile pins the Wolfi package that provides kustomize, which its setter names.
//
//go:embed env.yaml
var envFile []byte

const (
	// kustomizeBin is kustomize, run from the PATH: the Wolfi package installs it in
	// /usr/bin, and a runtime passed to Exec brings its own.
	kustomizeBin = "kustomize"
)

// Kustomize runs the kustomize CLI against Kubernetes manifests.
type Kustomize struct {
	// Ctr is the container the kustomize commands run in.
	Ctr *dagger.Container
}

// New installs kustomize at the version pinned in env.yaml and, when source is
// given, mounts it with the working directory set to path inside it.
func New(
	// The source directory, usually the repository root.
	// +optional
	source *dagger.Directory,
	// Directory inside source to run from, such as a kustomization's.
	// +optional
	// +default="."
	path string,
) (*Kustomize, error) {
	packages, err := wolfios.Packages(envFile)
	if err != nil {
		return nil, err
	}

	ctr := wolfi.New().Container(wolfi.WolfiContainerOpts{Packages: packages}).
		WithEntrypoint([]string{kustomizeBin})
	if source != nil {
		ctr = ctr.WithMountedDirectory(mount, source).WithWorkdir(pathpkg.Join(mount, path))
	}

	return &Kustomize{Ctr: ctr}, nil
}

// Pinned returns the version of kustomize pinned in env.yaml, for a module
// that must build against the same one.
func (*Kustomize) Pinned() (string, error) {
	pinned, err := workspace.Pinned(envFile, wolfios.Setter("kustomize"))
	if err != nil {
		return "", err
	}

	return pinned, nil
}

// WithCtr returns a Kustomize that runs in the given container.
func (*Kustomize) WithCtr(ctr *dagger.Container) *Kustomize {
	return &Kustomize{Ctr: ctr}
}

// WithExec runs kustomize with the given arguments.
func (m *Kustomize) WithExec(args []string) *Kustomize {
	return &Kustomize{
		Ctr: m.Ctr.WithExec(args, dagger.ContainerWithExecOpts{UseEntrypoint: true}),
	}
}

// Terminal opens an interactive /bin/sh in the current container.
func (m *Kustomize) Terminal() *dagger.Container {
	return m.Ctr.WithShell([]string{"/bin/sh"})
}
