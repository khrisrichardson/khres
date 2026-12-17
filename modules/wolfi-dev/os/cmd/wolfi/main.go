// Package main is a Dagger module providing the pinned Wolfi base image.
//
// Wolfi is rolling: Chainguard publishes wolfi-base only as latest, so the pin
// is that tag's digest.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	_ "embed"
	"fmt"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"

	"dagger/wolfi/internal/dagger"
)

// envFile pins wolfi-base, and the Wolfi packages of the build-base layer, which
// their setters name and apk.lock.json locks with their dependencies.
//
//go:embed env.yaml
var envFile []byte

// Wolfi provides a pinned Wolfi base container.
type Wolfi struct{}

// Container returns the pinned wolfi-base image, optionally with the given
// packages installed, pinned as name=version.
func (*Wolfi) Container(
	ctx context.Context,
	// +optional
	packages []string,
) (*dagger.Container, error) {
	ctr, err := cached(ctx)
	if err != nil {
		return nil, err
	}

	return uncached(add(ctr, packages)), nil
}

// apkCache is where apk keeps the packages it downloads.
const apkCache = "/var/cache/apk"

// cached returns the pinned wolfi-base image with the apk cache shared by every
// install mounted, locked, so two installs never write it at once.
func cached(ctx context.Context) (*dagger.Container, error) {
	base, err := pins.Pinned(envFile, baseSetter)
	if err != nil {
		return nil, err
	}

	platform, err := core.DefaultPlatform(ctx)
	if err != nil {
		return nil, fmt.Errorf("resolve default platform: %w", err)
	}

	ctr := core.
		NewContainer().
		From(baseSetter+":"+base).
		WithMountedCache(
			apkCache,
			core.NewCacheVolume("/var/cache/apk/wolfi/"+string(platform)),
			dagger.ContainerWithMountedCacheOpts{
				Sharing: dagger.CacheSharingModeLocked,
			},
		)

	return ctr, nil
}

// uncached returns ctr without the apk cache. The cache serves only installs,
// and a container that keeps it locked holds it for as long as it runs: a
// service would hold it until it stops, and an exec bound to that service and
// holding it too would wait for a service that waits for it.
func uncached(ctr *dagger.Container) *dagger.Container {
	return ctr.WithoutMount(apkCache)
}

// BuildBase returns the pinned image with the Wolfi packages env.yaml pins,
// build-base, Wolfi's C toolchain, installed as a layer of its own, then the
// given packages on top. Every
// toolchain that compiles C, the Go toolchain for cgo and cargo for crates'
// build scripts, builds on this one layer.
//
// The layer installs exactly the packages apk.lock.json holds, every one at its
// locked version, so no dependency is resolved from the index as it is at
// build time. A lock resolved for other pins fails, naming the generator that
// rewrites it.
func (*Wolfi) BuildBase(
	ctx context.Context,
	// +optional
	packages []string,
) (*dagger.Container, error) {
	layer, err := buildBaseLayer(ctx)
	if err != nil {
		return nil, err
	}

	ctr, err := cached(ctx)
	if err != nil {
		return nil, err
	}

	return uncached(add(add(ctr, layer), packages)), nil
}

// add installs packages, pinned as name=version, in one layer.
func add(ctr *dagger.Container, packages []string) *dagger.Container {
	if len(packages) == 0 {
		return ctr
	}
	// The apk cache volume outlives any one index, so refresh it: an exact pin
	// newer than the cached index cannot be installed. This runs only when the
	// package list changes, since Dagger caches it by its inputs.
	return ctr.WithExec(addCommand(packages))
}

// addCommand returns the apk add that installs packages, pinned as
// name=version.
func addCommand(packages []string) []string {
	return append([]string{apkBinary, "add", "--update-cache"}, packages...)
}

// baseSetter is wolfi-base's image repository, the setter of its pinned tag and
// digest in env.yaml.
const baseSetter = "cgr.dev/chainguard/wolfi-base"
