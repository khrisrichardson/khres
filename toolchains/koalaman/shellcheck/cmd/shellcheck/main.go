// Package main is a Dagger module for ShellCheck, the shell script linter, from
// the static binary of its GitHub release, pinned in env.yaml.
//
// It is written by hand: ShellCheck is a Haskell program, so dagger-generate,
// which writes modules for Go CLIs, cannot write it, and Wolfi packages
// neither ShellCheck nor a Haskell compiler to build it with. It installs the
// static binary from ShellCheck's GitHub release, pinned in env.yaml by tag and
// digest. ShellCheck signs no release, so the digest is all that fixes those
// bytes: the rule for it in toolchains/sigstore/cosign/policy.yaml skips
// signature verification and says why.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	_ "embed"
	"fmt"
	"strings"

	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/workspace"

	"dagger.io/dagger/core"

	"dagger/shellcheck/internal/dagger"
	"dagger/shellcheck/internal/dagger/clients/wolfi"
)

//go:embed env.yaml
var envFile []byte

const (
	// releases is where GitHub serves ShellCheck's release assets, by tag.
	releases = "https://github.com/koalaman/shellcheck/releases/download/"
	// latest starts the setter of a pinned asset: the URL GitHub serves it at
	// for the latest release.
	latest = "https://github.com/koalaman/shellcheck/releases/latest/download/"
	// bin is where the module puts shellcheck.
	bin = "/usr/local/bin/shellcheck"
	// mount is where a source directory is mounted.
	mount = "/mnt"
)

// assets are the patterns of the release assets env.yaml pins, by Go
// architecture: ShellCheck names its assets after uname's.
var assets = map[string]string{
	"amd64": "shellcheck-*.linux.x86_64.tar.gz",
	"arm64": "shellcheck-*.linux.aarch64.tar.gz",
}

// Shellcheck runs ShellCheck in a container.
type Shellcheck struct {
	// The container with shellcheck as its entrypoint.
	Ctr *dagger.Container
}

// New installs ShellCheck at the release pinned in env.yaml, with source
// mounted at /mnt as the working directory when given.
func New(
	ctx context.Context,
	// A directory for shellcheck to work in.
	// +optional
	source *dagger.Directory,
) (*Shellcheck, error) {
	file, err := binary(ctx)
	if err != nil {
		return nil, err
	}

	ctr := wolfi.New().Container().
		WithFile(bin, file).
		WithEntrypoint([]string{bin})
	if source != nil {
		ctr = ctr.WithMountedDirectory(mount, source).WithWorkdir(mount)
	}

	return &Shellcheck{Ctr: ctr}, nil
}

// Binary returns the shellcheck binary, which is static, for a container
// whose tool runs it.
func (*Shellcheck) Binary(ctx context.Context) (*dagger.File, error) {
	return binary(ctx)
}

// Install returns ctr with the shellcheck binary on its PATH, where a tool
// that runs shellcheck finds it.
func (*Shellcheck) Install(ctx context.Context, ctr *dagger.Container) (*dagger.Container, error) {
	file, err := binary(ctx)
	if err != nil {
		return nil, err
	}

	return ctr.WithFile(bin, file), nil
}

// binary downloads the release archive pinned for the engine's platform,
// checked against its pinned digest, and returns the binary in it.
func binary(ctx context.Context) (*dagger.File, error) {
	platform, err := core.DefaultPlatform(ctx)
	if err != nil {
		return nil, fmt.Errorf("resolve default platform: %w", err)
	}

	arch, ok := strings.CutPrefix(string(platform), "linux/")

	pattern := assets[arch]
	if !ok || pattern == "" {
		return nil, fmt.Errorf("shellcheck is pinned for linux/amd64 and linux/arm64, not %s",
			platform)
	}

	setter := latest + pattern

	tag, digest, err := workspace.PinnedDigest(envFile, setter)
	if err != nil {
		return nil, err
	}

	asset, err := workspace.Pinned(envFile, setter+"?asset")
	if err != nil {
		return nil, err
	}

	const archive, out = "/shellcheck.tar.gz", "/out"

	return wolfi.New().Container().
		WithFile(archive, core.HTTP(releases+tag+"/"+asset, dagger.HTTPOpts{Checksum: digest})).
		WithExec([]string{"mkdir", out}).
		WithExec([]string{"tar", "-xzf", archive, "-C", out}).
		File(out + "/shellcheck-" + tag + "/shellcheck"), nil
}

// Pinned returns the release of ShellCheck pinned in env.yaml, for a module
// that must build against the same one.
func (*Shellcheck) Pinned() (string, error) {
	// Every platform's asset is from the same release.
	tag, _, err := workspace.PinnedDigest(envFile, latest+assets["amd64"])
	if err != nil {
		return "", err
	}

	return tag, nil
}

// WithCtr returns a Shellcheck running in ctr.
func (*Shellcheck) WithCtr(ctr *dagger.Container) *Shellcheck {
	return &Shellcheck{Ctr: ctr}
}

// WithExec runs shellcheck with args and returns the Shellcheck left after it.
func (m *Shellcheck) WithExec(args []string) *Shellcheck {
	return &Shellcheck{
		Ctr: m.Ctr.WithExec(args, dagger.ContainerWithExecOpts{UseEntrypoint: true}),
	}
}

// Terminal opens an interactive shell in the container.
func (m *Shellcheck) Terminal() *dagger.Container {
	return m.Ctr.WithShell([]string{"/bin/sh"})
}
