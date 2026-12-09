// Package main is a Dagger module for the CodeQL CLI, from the Actions-only
// bundle of github/codeql-action's release, pinned in env.yaml.
//
// It is written by hand: CodeQL is not open source, so Wolfi packages it not,
// and dagger-generate, which writes modules for Go CLIs, cannot write it. It
// installs the bundle codeql-action releases as codeql-bundle-v<version>, the
// CLI with the queries for one language, by tag and digest. GitHub attests
// each asset only as part of an immutable release, which says nothing of what
// built it, so the digest is all that fixes those bytes: the rule for it in
// toolchains/sigstore/cosign/policy.yaml skips signature verification and says
// why.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	_ "embed"
	"fmt"

	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/workspace"
	"github.com/khrisrichardson/khres/toolchains/wolfi-dev/os/pkg/wolfios"

	"dagger.io/dagger/core"

	"dagger/codeql/internal/dagger"
	"dagger/codeql/internal/dagger/clients/wolfi"
)

//go:embed env.yaml
var envFile []byte

const (
	// releases is where GitHub serves codeql-action's release assets, by tag.
	releases = "https://github.com/github/codeql-action/releases/download/"
	// asset is the Actions-only bundle: the CLI and the Actions queries, a
	// sixth of the whole bundle. Its name is the same in every release.
	asset = "codeql-bundle-actions-linux64.tar.zst"
	// setter is the setter of the pinned bundle: the URL GitHub serves it at
	// for the latest release.
	setter = "https://github.com/github/codeql-action/releases/latest/download/" + asset
	// platform is the one platform the bundle is built for.
	platform = "linux/amd64"
	// home is where the module unpacks the bundle, and bin the CLI in it.
	home = "/opt"
	bin  = home + "/codeql/codeql"
	// mount is where a source directory is mounted.
	mount = "/mnt"
)

// Codeql runs the CodeQL CLI in a container.
type Codeql struct {
	// The container with codeql as its entrypoint.
	Ctr *dagger.Container
}

// New installs the CodeQL bundle pinned in env.yaml, with source mounted at
// /mnt as the working directory when given.
func New(
	ctx context.Context,
	// A directory for codeql to work in.
	// +optional
	source *dagger.Directory,
) (*Codeql, error) {
	got, err := core.DefaultPlatform(ctx)
	if err != nil {
		return nil, fmt.Errorf("resolve default platform: %w", err)
	}
	if string(got) != platform {
		return nil, fmt.Errorf("the CodeQL bundle is built for %s, not %s", platform, got)
	}
	tag, digest, err := workspace.PinnedDigest(envFile, setter)
	if err != nil {
		return nil, err
	}
	packages, err := wolfios.Packages(envFile)
	if err != nil {
		return nil, err
	}
	const archive = "/codeql.tar.zst"
	ctr := wolfi.New().Container(wolfi.WolfiContainerOpts{Packages: packages}).
		WithFile(archive, core.HTTP(releases+tag+"/"+asset, dagger.HTTPOpts{Checksum: digest})).
		// Wolfi's tar is BusyBox's, which reads no zstd, so zstd unpacks it.
		WithExec([]string{"sh", "-c", "set -o pipefail; zstd -dc " + archive + " | tar -x -C " + home}).
		WithoutFile(archive).
		WithEntrypoint([]string{bin})
	if source != nil {
		ctr = ctr.WithMountedDirectory(mount, source).WithWorkdir(mount)
	}
	return &Codeql{Ctr: ctr}, nil
}

// Pinned returns the release of the CodeQL bundle pinned in env.yaml, such as
// codeql-bundle-v2.27.6, for a module that must use the same one.
func (*Codeql) Pinned() (string, error) {
	tag, _, err := workspace.PinnedDigest(envFile, setter)
	if err != nil {
		return "", err
	}
	return tag, nil
}

// WithCtr returns a Codeql running in ctr.
func (*Codeql) WithCtr(ctr *dagger.Container) *Codeql {
	return &Codeql{Ctr: ctr}
}

// WithExec runs codeql with args and returns the Codeql left after it.
func (m *Codeql) WithExec(args []string) *Codeql {
	return &Codeql{
		Ctr: m.Ctr.WithExec(args, dagger.ContainerWithExecOpts{UseEntrypoint: true}),
	}
}

// Terminal opens an interactive shell in the container.
func (m *Codeql) Terminal() *dagger.Container {
	return m.Ctr.WithShell([]string{"/bin/sh"})
}
