// Package main is a Dagger module for the CodeQL CLI, from the one-language
// bundles of github/codeql-action's release, pinned in env.yaml.
//
// It is written by hand: CodeQL is not open source, so Wolfi packages it not,
// and dagger-generate, which writes modules for Go CLIs, cannot write it. It
// installs a bundle codeql-action releases as codeql-bundle-v<version>, the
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
	// latest is where GitHub serves the latest release's assets, which the
	// setter of each pinned bundle names.
	latest = "https://github.com/github/codeql-action/releases/latest/download/"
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

// asset returns the name of the bundle of one language: the CLI and that
// language's queries, a fifth of the whole bundle or less. Its name is the same
// in every release.
func asset(language string) string {
	return "codeql-bundle-" + language + "-linux64.tar.zst"
}

// New installs the Actions bundle pinned in env.yaml, whose extractor needs no
// build, with source mounted at /mnt as the working directory when given. A
// language whose extractor builds the code installs its Bundle in a container
// with that toolchain, and runs there through WithCtr.
func New(
	ctx context.Context,
	// A directory for codeql to work in.
	// +optional
	source *dagger.Directory,
) (*Codeql, error) {
	bundle, err := (&Codeql{}).Bundle(ctx, "actions")
	if err != nil {
		return nil, err
	}

	ctr := wolfi.New().Container().WithDirectory(home+"/codeql", bundle).
		WithEntrypoint([]string{bin})
	if source != nil {
		ctr = ctr.WithMountedDirectory(mount, source).WithWorkdir(mount)
	}

	return &Codeql{Ctr: ctr}, nil
}

// Bundle returns the CodeQL bundle of language pinned in env.yaml, unpacked:
// the CLI, at codeql in it, and that language's queries, for a module to
// install in its own container, such as one with the toolchain the language's
// extractor builds with.
func (*Codeql) Bundle(
	ctx context.Context,
	// The language whose bundle to return, one env.yaml pins, such as go.
	language string,
) (*dagger.Directory, error) {
	got, err := core.DefaultPlatform(ctx)
	if err != nil {
		return nil, fmt.Errorf("resolve default platform: %w", err)
	}

	if string(got) != platform {
		return nil, fmt.Errorf("the CodeQL bundle is built for %s, not %s", platform, got)
	}

	tag, digest, err := workspace.PinnedDigest(envFile, latest+asset(language))
	if err != nil {
		return nil, fmt.Errorf("the CodeQL bundle for %s: %w", language, err)
	}

	packages, err := wolfios.Packages(envFile)
	if err != nil {
		return nil, err
	}

	const archive = "/codeql.tar.zst"

	return wolfi.New().Container(wolfi.WolfiContainerOpts{Packages: packages}).
		WithFile(archive, core.HTTP(releases+tag+"/"+asset(language),
			dagger.HTTPOpts{Checksum: digest})).
		// Wolfi's tar is BusyBox's, which reads no zstd, so zstd unpacks it.
		WithExec([]string{"sh", "-c", "set -o pipefail; zstd -dc " + archive + " | tar -x -C " + home}).
		Directory(home + "/codeql"), nil
}

// Pinned returns the release of the CodeQL bundle of language pinned in
// env.yaml, such as codeql-bundle-v2.27.6, for a module that must use the
// same one.
func (*Codeql) Pinned(
	// The language whose bundle to name.
	// +optional
	// +default="actions"
	language string,
) (string, error) {
	tag, _, err := workspace.PinnedDigest(envFile, latest+asset(language))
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
