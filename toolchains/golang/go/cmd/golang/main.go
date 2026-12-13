// Package main is a Dagger module for the Go toolchain, from pinned Wolfi
// packages on the wolfi module's build-base layer, with shared module and build
// caches and one method per go subcommand. It is named golang, not go, the name
// the Go SDK gives the dagger/go dependency of every module it builds.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	_ "embed"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/khrisrichardson/khres/toolchains/wolfi-dev/os/pkg/wolfios"

	"dagger.io/dagger/core"

	"dagger/golang/internal/dagger"
	"dagger/golang/internal/dagger/clients/wolfi"
)

// envFile pins the Wolfi packages the toolchain installs, which their setters name.
//
//go:embed env.yaml
var envFile []byte

// mount is where the source directory is mounted in the container.
const mount = "/mnt"

// goBinary is the toolchain entrypoint.
const goBinary = "go"

// goPackage is the name of Wolfi's Go package, which a minor version, go-1.27,
// suffixes.
const goPackage = "go"

// Golang runs Go toolchain commands in a container.
type Golang struct {
	// The container the commands run in.
	Ctr *dagger.Container

	// The source directory, mounted at /mnt.
	Source *dagger.Directory

	// The working directory set by WithWorkDir; empty means the source mount.
	WorkDir string
}

// New returns a Go toolchain container, with source mounted at /mnt when given,
// minus .git, node_modules and vendor directories.
//
// The toolchain is Go and git on the pinned Wolfi image's build-base layer,
// whose C toolchain the race detector's cgo needs. GOPATH is /go, so installed tools land in
// /go/bin, which is on PATH, and the module and build caches are shared by every
// module building on it. Both caches are safe for concurrent use, so the volumes
// are not locked.
func New(
	// The source directory containing the Go project.
	// +optional
	source *dagger.Directory,
) (*Golang, error) {
	pkgs, err := wolfios.Packages(envFile)
	if err != nil {
		return nil, err
	}

	if source != nil {
		// Copy into an empty directory so the excludes actually drop files.
		source = core.NewDirectory().WithDirectory(".", source, dagger.DirectoryWithDirectoryOpts{
			Exclude: []string{
				".git",
				"**/node_modules",
				"**/vendor",
			},
		})
	}

	ctr := wolfi.New().BuildBase(wolfi.WolfiBuildBaseOpts{Packages: pkgs}).
		WithEntrypoint([]string{goBinary}).
		WithEnvVariable("GOPATH", "/go").
		WithEnvVariable("PATH", "/go/bin:${PATH}", dagger.ContainerWithEnvVariableOpts{Expand: true}).
		WithEnvVariable("GOCACHE", "/root/.cache/go-build").
		WithEnvVariable("GOMODCACHE", "/go/pkg/mod").
		WithEnvVariable("GOTOOLCHAIN", "local").
		// Static binaries by default, so they run on any base image;
		// test turns cgo back on for the race detector.
		WithEnvVariable("CGO_ENABLED", "0").
		WithMountedCache("/go/pkg/mod", core.NewCacheVolume("go-mod")).
		WithMountedCache("/root/.cache/go-build", core.NewCacheVolume("go-build"))

	if source != nil {
		ctr = ctr.WithDirectory(mount, source)
	}

	return &Golang{
		Ctr:     ctr.WithWorkdir(mount),
		Source:  source,
		WorkDir: "",
	}, nil
}

// Pinned returns the version of Wolfi's Go package pinned in env.yaml, for a
// module that must build against the same Go. The package is go-<minor>, so it
// is found among the pins by name, and an upgrade to the next minor, which
// renames it, changes nothing here.
func (*Golang) Pinned() (string, error) {
	packages, err := wolfios.Packages(envFile)
	if err != nil {
		return "", err
	}

	var found []string

	for _, p := range packages {
		name, version, _ := strings.Cut(p, "=")
		if name == goPackage || strings.HasPrefix(name, goPackage+"-") {
			found = append(found, version)
		}
	}

	if len(found) != 1 {
		return "", fmt.Errorf("env.yaml pins %q: want one Go package", packages)
	}

	return found[0], nil
}

// WithWorkDir sets the working directory. A relative path is relative to the
// source mounted at /mnt; an absolute path is used as given.
func (m *Golang) WithWorkDir(path string) *Golang {
	target := workDir(path)

	return &Golang{
		Ctr:     m.Ctr.WithWorkdir(target),
		Source:  m.Source,
		WorkDir: target,
	}
}

// workDir resolves path against the source mount at /mnt unless it is absolute.
func workDir(path string) string {
	if filepath.IsAbs(path) {
		return filepath.ToSlash(filepath.Clean(path))
	}

	return filepath.ToSlash(filepath.Join(mount, path))
}

// WithExec appends raw arguments to the Go toolchain entrypoint.
func (m *Golang) WithExec(args []string) *Golang {
	if len(args) == 0 {
		return m
	}

	return &Golang{
		Ctr:     m.Ctr.WithExec(args, dagger.ContainerWithExecOpts{UseEntrypoint: true}),
		Source:  m.Source,
		WorkDir: m.WorkDir,
	}
}

// WithEnv sets an environment variable for every command that follows.
func (m *Golang) WithEnv(name, value string) *Golang {
	return &Golang{
		Ctr:     m.Ctr.WithEnvVariable(name, value),
		Source:  m.Source,
		WorkDir: m.WorkDir,
	}
}

// WithCtr replaces the container, keeping the source and working directory.
func (m *Golang) WithCtr(ctr *dagger.Container) *Golang {
	return &Golang{
		Ctr:     ctr,
		Source:  m.Source,
		WorkDir: m.WorkDir,
	}
}

// Directory returns the container's current working directory.
func (m *Golang) Directory() *dagger.Directory {
	return m.Ctr.Directory(".")
}

// Terminal opens an interactive shell in the container.
func (m *Golang) Terminal() *dagger.Container {
	return m.Ctr.WithShell([]string{"/bin/sh"})
}
