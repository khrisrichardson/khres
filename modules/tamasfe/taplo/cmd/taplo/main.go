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
	"errors"
	pathpkg "path"
	"strings"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"

	"dagger/taplo/internal/dagger"
	"dagger/taplo/internal/dagger/clients/cargo"
	"dagger/taplo/internal/dagger/clients/wolfi"
)

const (
	// crate is the crate taplo is built from.
	crate = "taplo-cli"
	// setter is the setter env.yaml pins the version of crate by.
	setter = "https://crates.io/crates/" + crate
	// bin is the taplo executable.
	bin = "/usr/local/bin/taplo"
	// mount is where the source directory is mounted.
	mount = "/mnt"
	// findingsExitCode is the status taplo exits with when it found something.
	findingsExitCode = 1
)

// Taplo runs taplo against a source directory.
type Taplo struct {
	// The container with taplo as its entrypoint.
	Ctr *dagger.Container

	// +private
	Source *dagger.Directory

	// +private
	Path string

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
	version, err := pinned(setter)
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

	return &Taplo{Ctr: ctr, Source: source, Path: path, Args: args}, nil
}

// Pinned returns the version of taplo pinned in env.yaml, for a module that
// must build against the same one.
func (*Taplo) Pinned() (string, error) {
	return pinned(setter)
}

// WithCtr returns a Taplo running in ctr with the same arguments.
func (m *Taplo) WithCtr(ctr *dagger.Container) *Taplo {
	return &Taplo{Ctr: ctr, Source: m.Source, Path: m.Path, Args: m.Args}
}

// Run runs taplo with the configured arguments and returns its output; it
// fails when taplo exits non-zero.
func (m *Taplo) Run(ctx context.Context) (string, error) {
	return m.Ctr.
		WithExec(m.Args, dagger.ContainerWithExecOpts{UseEntrypoint: true}).
		Stdout(ctx)
}

// Check runs taplo with the configured arguments, usually fmt --check and a
// list of files, on the source and fails unless it ran clean. Its receipt, a
// SARIF run, names the version of taplo env.yaml pins, the files of the source
// it examined and its exit status, on the error when it fails and in the trace
// either way. taplo reports in text, which no parser reads, so findings carry
// what it printed and no count of them: the arguments decide its form, so a
// caller that needs each finding sets them and reads what they print.
//
// taplo exits 1 for a file to format and for one that is not TOML, so either is
// findings, and what it printed says which. Any other status but 0 means it could
// not run, as does a source with no files, which examined nothing. taplo itself
// uses its defaults in place of a configuration it cannot read, and exits 0.
func (m *Taplo) Check(ctx context.Context) error {
	run, err := m.examine(ctx)
	if err != nil {
		outcome.Failed(run, declaration.Explain(err))
	}

	outcome.Record(ctx, run)

	return outcome.Err(run)
}

// examine runs taplo on the source and returns its receipt, and why it could
// not, if it could not.
func (m *Taplo) examine(ctx context.Context) (*sarif.Run, error) {
	version, err := m.Pinned()
	run := outcome.NewRun("taplo", version)

	if err != nil {
		return run, err
	}

	if m.Source != nil {
		var entries []string

		if entries, err = m.Source.Directory(m.Path).Glob(ctx, "**/*"); err != nil {
			return run, err
		}

		for _, entry := range entries {
			// A directory's entry ends in a slash; only files are examined.
			if !strings.HasSuffix(entry, "/") {
				run.AddDistinctArtifact(pathpkg.Join(m.Path, entry))
			}
		}
	}

	invocation := run.Invocations[0]
	if len(run.Artifacts) == 0 {
		invocation.WithExecutionSuccessful(true)

		return run, nil
	}

	ran := m.Ctr.WithExec(m.Args, dagger.ContainerWithExecOpts{
		UseEntrypoint: true, Expect: dagger.ReturnTypeAny,
	})

	code, err := ran.ExitCode(ctx)
	if err != nil {
		return run, err
	}

	invocation.WithExitCode(code)

	stdout, err := ran.Stdout(ctx)
	if err != nil {
		return run, err
	}

	stderr, err := ran.Stderr(ctx)
	if err != nil {
		return run, err
	}

	switch code {
	case 0:
		run.Results = []*sarif.Result{}
	case findingsExitCode:
		outcome.Unparsed(run, stdout+"\n"+stderr)
	default:
		// The receipt records the status, so the reason is what taplo said.
		if stderr = strings.TrimSpace(stderr); stderr == "" {
			stderr = "taplo printed nothing on stderr"
		}

		return run, errors.New(stderr)
	}

	invocation.WithExecutionSuccessful(true)

	return run, nil
}

// Changes runs taplo with the configured arguments and returns what it changed
// in the source: the files it wrote, added or removed, and no other.
func (m *Taplo) Changes() *dagger.Changeset {
	return m.Ctr.
		WithExec(m.Args, dagger.ContainerWithExecOpts{UseEntrypoint: true}).
		Directory(mount).
		Changes(m.Ctr.Directory(mount))
}

// Terminal opens an interactive shell where taplo would run.
func (m *Taplo) Terminal() *dagger.Container {
	return m.Ctr.WithShell([]string{"/bin/sh"})
}
