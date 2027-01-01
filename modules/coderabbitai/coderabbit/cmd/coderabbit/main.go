// Package main is a Dagger module for the CodeRabbit CLI, from the binary of
// its release, pinned in pinned.go, and for a CodeRabbit review of the
// workspace's changes, run locally.
//
// It is written by hand: the CLI is not open source, so Wolfi packages it not,
// and the tool generators, which write modules for Go CLIs and npm packages,
// cannot write it: the npm package coderabbit downloads the binary when it is
// installed, so pinning the package pins nothing the CLI runs. It installs the
// archive CodeRabbit's release directory serves, by version and digest, which
// coderabbitai/coderabbit keeps current. CodeRabbit signs each release's
// SHA256SUMS with keys only its install script publishes, so the digest is all
// that fixes those bytes: the rule for it in the cosign policy skips
// signature verification and says why.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	"fmt"
	"strings"

	"dagger.io/dagger/core"

	"dagger/coderabbit/internal/dagger"
	"dagger/coderabbit/internal/dagger/clients/wolfi"
)

const (
	// releases is where CodeRabbit serves its release archives, by version.
	releases = "https://cli.coderabbit.ai/releases/"
	// bin is where the module puts coderabbit.
	bin = "/usr/local/bin/coderabbit"
	// mount is where a source directory is mounted.
	mount = "/mnt"
	// home is the home directory of a review, in memory: the CLI saves its
	// login in it, and no layer may keep that.
	home = "/run/coderabbit"
)

// archives are the archives pinned.go pins, by Go architecture. CodeRabbit names
// its x86-64 archive x64.
var archives = map[string]struct{ name, pin string }{
	"amd64": {name: "coderabbit-linux-x64.zip", pin: amd64Pin},
	"arm64": {name: "coderabbit-linux-arm64.zip", pin: arm64Pin},
}

// Coderabbit runs the CodeRabbit CLI in a container.
type Coderabbit struct {
	// The container with coderabbit as its entrypoint.
	Ctr *dagger.Container
}

// New installs the CodeRabbit CLI at the release pinned in pinned.go, beside
// git, which it reads the changes to review with, and with source mounted at
// /mnt as the working directory when given.
func New(
	ctx context.Context,
	// A directory for coderabbit to work in.
	// +optional
	source *dagger.Directory,
) (*Coderabbit, error) {
	file, err := binary(ctx)
	if err != nil {
		return nil, err
	}

	ctr := wolfi.New().Container(wolfi.WolfiContainerOpts{
		Packages: wolfiPackages, Lock: wolfiLock(),
	}).
		WithFile(bin, file).
		WithEntrypoint([]string{bin})
	if source != nil {
		ctr = ctr.WithMountedDirectory(mount, source).WithWorkdir(mount)
	}

	return &Coderabbit{Ctr: ctr}, nil
}

// Binary returns the coderabbit binary, for a container whose tool runs it.
func (*Coderabbit) Binary(ctx context.Context) (*dagger.File, error) {
	return binary(ctx)
}

// binary downloads the release archive pinned for the engine's platform,
// checked against its pinned digest, and returns the binary in it.
func binary(ctx context.Context) (*dagger.File, error) {
	platform, err := core.DefaultPlatform(ctx)
	if err != nil {
		return nil, fmt.Errorf("resolve default platform: %w", err)
	}

	arch, isLinux := strings.CutPrefix(string(platform), "linux/")

	archive, ok := archives[arch]
	if !isLinux || !ok {
		return nil, fmt.Errorf("coderabbit is pinned for linux/amd64 and linux/arm64, not %s",
			platform)
	}

	version, digest, _ := strings.Cut(archive.pin, "@")

	const zip, out = "/coderabbit.zip", "/out"

	return wolfi.New().Container().
		WithFile(zip, core.HTTP(
			releases+version+"/"+archive.name, dagger.HTTPOpts{Checksum: digest},
		)).
		WithExec([]string{"mkdir", out}).
		WithExec([]string{"unzip", "-q", zip, "-d", out}).
		File(out + "/coderabbit"), nil
}

// Pinned returns the release of the CodeRabbit CLI pinned in pinned.go.
func (*Coderabbit) Pinned() string {
	// Every platform's archive is from the same release.
	version, _, _ := strings.Cut(amd64Pin, "@")

	return version
}

// Review returns CodeRabbit's review of the workspace's changes, as the
// NDJSON its CLI writes for an agent to read: the uncommitted changes, or,
// with base, every change since that commit. The review runs on CodeRabbit's
// service, which the key authenticates to, so it is never a check: it needs
// that key, and the Free plan allows a few reviews an hour.
// +cache="session"
func (m *Coderabbit) Review(
	ctx context.Context,
	ws *dagger.Workspace,
	// A CodeRabbit API key, which the CLI logs in with.
	apiKey *dagger.Secret,
	// The commit to review the changes since, such as the merge base with
	// main. Without it, only the uncommitted changes are reviewed.
	// +optional
	base string,
) (string, error) {
	tree := ws.Directory("/", dagger.WorkspaceDirectoryOpts{
		Exclude: []string{".git"}, Gitignore: true,
	}).WithDirectory(".git", ws.Git().Directory())

	args := []string{"review", "--agent", "--uncommitted"}
	if base != "" {
		args = append(args[:2], "--base-commit", base)
	}
	// The CLI takes a key only as an argument, which the shell fills in, so that
	// a trace shows the variable and not the key. It saves the key under HOME.
	const login = `"$0" auth login --api-key "$CODERABBIT_API_KEY" >/dev/null && exec "$0" "$@"`

	return m.Ctr.
		WithMountedDirectory(mount, tree).
		WithWorkdir(mount).
		WithMountedTemp(home).
		WithEnvVariable("HOME", home).
		WithSecretVariable("CODERABBIT_API_KEY", apiKey).
		WithExec(append([]string{"sh", "-c", login, bin}, args...)).
		Stdout(ctx)
}

// WithCtr returns a Coderabbit running in ctr.
func (*Coderabbit) WithCtr(ctr *dagger.Container) *Coderabbit {
	return &Coderabbit{Ctr: ctr}
}

// WithExec runs coderabbit with args and returns the Coderabbit left after it.
func (m *Coderabbit) WithExec(args []string) *Coderabbit {
	return &Coderabbit{
		Ctr: m.Ctr.WithExec(args, dagger.ContainerWithExecOpts{UseEntrypoint: true}),
	}
}

// Terminal opens an interactive shell in the container.
func (m *Coderabbit) Terminal() *dagger.Container {
	return m.Ctr.WithShell([]string{"/bin/sh"})
}
