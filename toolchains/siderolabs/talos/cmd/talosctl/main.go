// Package main is a Dagger module for talosctl, the Talos Linux CLI, from the
// siderolabs/talos signed release assets pinned in env.yaml, with one method
// per subcommand.
//
// It downloads talosctl from the siderolabs/talos release pinned in env.yaml, for the
// engine's platform, and installs it only once it matches its pinned sha256
// digest.
// It runs in the pinned Wolfi image, so nothing but dagger is needed on the
// host. Bindings regenerates commands.gen.go for that release.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// dagger-generate/toolchains writes this file from templates/main.go.tmpl in
// toolchains/dagger/dagger/cmd/generate; edit the template, not this file.

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"strings"

	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/workspace"
	"github.com/khrisrichardson/khres/toolchains/wolfi-dev/os/pkg/wolfios"

	"dagger.io/dagger/core"

	"dagger/talosctl/internal/dagger"
	"dagger/talosctl/internal/dagger/clients/wolfi"
)

//go:embed env.yaml
var envFile []byte

const (
	// releases is where siderolabs/talos publishes its release assets.
	releases = "https://github.com/siderolabs/talos/releases/download/"
	// assetSetter, with the architecture, is the setter of the pinned release's
	// tag and the asset's digest, tag@sha256:<hex>, in env.yaml.
	assetSetter = "https://github.com/siderolabs/talos/releases/latest/download/talosctl-linux-"
	// bin is where talosctl is installed.
	bin = "/usr/local/bin/talosctl"
	// mount is where a source directory is mounted.
	mount = "/mnt"
)

// Talosctl runs talosctl in a container.
type Talosctl struct {
	// The container with talosctl as its entrypoint.
	Ctr *dagger.Container
}

// New installs talosctl at the release pinned in env.yaml, with source
// mounted at /mnt as the working directory when given.
func New(
	ctx context.Context,
	// A directory for talosctl to work in.
	// +optional
	source *dagger.Directory,
) (*Talosctl, error) {
	packages, err := wolfiPackages()
	if err != nil {
		return nil, err
	}

	platform, err := core.DefaultPlatform(ctx)
	if err != nil {
		return nil, fmt.Errorf("resolve default platform: %w", err)
	}
	arch, ok := strings.CutPrefix(string(platform), "linux/")
	if !ok || (arch != "amd64" && arch != "arm64") {
		return nil, fmt.Errorf("talosctl is pinned for linux/amd64 and linux/arm64, not %s", platform)
	}
	tag, digest, err := workspace.PinnedDigest(envFile, assetSetter+arch)
	if err != nil {
		return nil, err
	}
	// The engine refuses a download whose content does not match its pinned digest.
	file := core.HTTP(releases+tag+"/talosctl-linux-"+arch,
		dagger.HTTPOpts{Checksum: digest, Permissions: 0o755})

	ctr := wolfi.New().Container(wolfi.WolfiContainerOpts{Packages: packages}).
		WithFile(bin, file).
		WithEntrypoint([]string{bin})
	if source != nil {
		ctr = ctr.WithMountedDirectory(mount, source).WithWorkdir(mount)
	}

	return &Talosctl{Ctr: ctr}, nil
}

// Binary returns talosctl itself, for another module to install in its own
// container.
func (m *Talosctl) Binary() *dagger.File {
	return m.Ctr.File(bin)
}

// wolfiPackages returns the Wolfi packages env.yaml pins, as apk add takes them:
// those talosctl runs with, such as git for a CLI that reads a repository's
// history, and none when it pins none.
func wolfiPackages() ([]string, error) {
	packages, err := wolfios.Packages(envFile)
	if err != nil && !errors.Is(err, wolfios.ErrNoPackages) {
		return nil, err
	}
	return packages, nil
}

// Pinned returns the release of talosctl pinned in env.yaml, for a
// module that must build against the same one.
func (*Talosctl) Pinned() (string, error) {
	// Every platform's asset is from the same release.
	tag, _, err := workspace.PinnedDigest(envFile, assetSetter+"amd64")
	if err != nil {
		return "", err
	}
	return tag, nil
}

// WithCtr returns a Talosctl running in ctr.
func (*Talosctl) WithCtr(ctr *dagger.Container) *Talosctl {
	return &Talosctl{Ctr: ctr}
}

// WithExec runs talosctl with args and returns the Talosctl left after it.
func (m *Talosctl) WithExec(args []string) *Talosctl {
	return &Talosctl{
		Ctr: m.Ctr.WithExec(args, dagger.ContainerWithExecOpts{UseEntrypoint: true}),
	}
}

// Terminal opens an interactive shell in the container.
func (m *Talosctl) Terminal() *dagger.Container {
	return m.Ctr.WithShell([]string{"/bin/sh"})
}
