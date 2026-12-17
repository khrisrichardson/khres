// Package main is a Dagger module for taplo, the TOML toolkit, built with cargo
// install at the crate version pinned in env.yaml.
//
// It builds taplo with the cargo module from the taplo-cli crate, at the
// version pinned in env.yaml, which the rust-lang/cargo transformer keeps current, and runs
// it on the pinned Wolfi image. Wolfi has no taplo package, and the npm package
// lags the Rust releases.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	pathpkg "path"
	"regexp"
	"strings"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/workspace"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"

	"dagger/taplo/internal/dagger"
	"dagger/taplo/internal/dagger/clients/cargo"
	"dagger/taplo/internal/dagger/clients/wolfi"
)

//go:embed env.yaml
var envFile []byte

const (
	// crate is the crate taplo is built from.
	crate = "taplo-cli"
	// setter is the setter env.yaml pins the version of crate by.
	setter = "https://crates.io/crates/" + crate
	// bin is the taplo executable.
	bin = "/usr/local/bin/taplo"
	// mount is where the source directory is mounted.
	mount = "/mnt"
)

// unformatted matches the line taplo fmt --check logs for each file it would
// reformat.
var unformatted = regexp.MustCompile(`not properly formatted path="` + mount + `/([^"]+)"`)

// Taplo runs taplo against a source directory.
type Taplo struct {
	// The container with taplo as its entrypoint.
	Ctr *dagger.Container

	// +private
	Args []string
}

// New installs taplo at the version pinned in env.yaml and, when source is
// given, mounts it with the working directory set to path inside it.
func New(
	// The source directory, usually the repository root.
	// +optional
	source *dagger.Directory,
	// Directory inside source to run from.
	// +optional
	// +default="."
	path string,
	// Arguments to taplo.
	// +optional
	args []string,
) (*Taplo, error) {
	version, err := pins.Pinned(envFile, setter)
	if err != nil {
		return nil, err
	}

	taplo := cargo.New().Install(crate, version, "taplo")

	ctr := wolfi.New().Container().
		WithFile(bin, taplo).
		WithEntrypoint([]string{bin})
	if source != nil {
		ctr = ctr.WithMountedDirectory(mount, source).WithWorkdir(pathpkg.Join(mount, path))
	}

	return &Taplo{Ctr: ctr, Args: args}, nil
}

// Pinned returns the version of taplo pinned in env.yaml, for a module that
// must build against the same one.
func (*Taplo) Pinned() (string, error) {
	pinned, err := pins.Pinned(envFile, setter)
	if err != nil {
		return "", err
	}

	return pinned, nil
}

// WithCtr returns a Taplo running in ctr with the same arguments.
func (m *Taplo) WithCtr(ctr *dagger.Container) *Taplo {
	return &Taplo{Ctr: ctr, Args: m.Args}
}

// Run runs taplo with the configured arguments and returns its output; it
// fails when taplo exits non-zero.
func (m *Taplo) Run(ctx context.Context) (string, error) {
	return m.Ctr.
		WithExec(m.Args, dagger.ContainerWithExecOpts{UseEntrypoint: true}).
		Stdout(ctx)
}

// Check runs taplo with the configured arguments, usually fmt --check and a
// list of files, and fails when it exits non-zero. taplo's own diff output is
// always colored, so the error lists the files fmt --check would reformat
// instead.
func (m *Taplo) Check(ctx context.Context) error {
	_, err := m.Ctr.
		WithExec(m.Args, dagger.ContainerWithExecOpts{UseEntrypoint: true}).
		Sync(ctx)
	if exec, ok := errors.AsType[*core.ExecError](err); ok {
		matches := unformatted.FindAllStringSubmatch(exec.Stderr, -1)

		paths := make([]string, 0, len(matches))
		for _, match := range matches {
			paths = append(paths, match[1])
		}

		if len(paths) > 0 {
			return fmt.Errorf("taplo would reformat %d files:\n%s",
				len(paths), strings.Join(paths, "\n"))
		}
	}

	if err != nil {
		return fmt.Errorf("taplo: %w", workspace.Explain(err))
	}

	return nil
}

// Directory runs taplo with the configured arguments and returns the source
// as taplo left it.
func (m *Taplo) Directory() *dagger.Directory {
	return m.Ctr.
		WithExec(m.Args, dagger.ContainerWithExecOpts{UseEntrypoint: true}).
		Directory(mount)
}

// Terminal opens an interactive shell where taplo would run.
func (m *Taplo) Terminal() *dagger.Container {
	return m.Ctr.WithShell([]string{"/bin/sh"})
}
