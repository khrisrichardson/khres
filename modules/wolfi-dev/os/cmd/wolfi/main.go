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
	"errors"
	"fmt"
	"os"
	"strings"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/wolfi-dev/os/pkg/wolfios"

	"dagger/wolfi/internal/dagger"
)

// envFile pins wolfi-base, and the Wolfi packages of the build-base layer, which
// their setters name and apk.lock.json locks with their dependencies.
//
//go:embed env.yaml
var envFile []byte

// envName is the name of envFile in this module's directory.
const envName = "env.yaml"

// Wolfi provides a pinned Wolfi base container.
type Wolfi struct{}

// Container returns the pinned wolfi-base image, optionally with the given
// packages installed, pinned as name=version.
//
// With lock, the lock PackageLock returns for the packages, it installs
// exactly what the lock holds, every package at its locked version, so no
// dependency is resolved from the index as it is at build time. With a lock
// resolved for other pins, it installs the packages as installed says.
func (*Wolfi) Container(
	ctx context.Context,
	// +optional
	packages []string,
	// +optional
	lock *dagger.File,
) (*dagger.Container, error) {
	ctr, err := cached(ctx)
	if err != nil {
		return nil, err
	}

	if lock != nil {
		if packages, err = installed(ctx, lock, packages, nil); err != nil {
			return nil, err
		}
	}

	return uncached(add(ctr, packages)), nil
}

// installed returns what to install of packages, pinned as name=version, with
// lock, the lock PackageLock returns for them: every package the lock holds,
// at its locked version. On layer, the build base's packages, it holds those
// that move none of them.
//
// A lock resolved for other pins is stale, and then the packages install
// unlocked, as named, with a line on stderr naming the generator that
// rewrites the lock. They do not fail: a module installs its packages when it
// is built, and its WolfiLock generator, which rewrites the lock, runs on the
// module, so a module that failed on a stale lock could never rewrite it. The
// reconcile's stale check holds every lock in the tree to its pins.
func installed(ctx context.Context, lock *dagger.File, packages, layer []string) ([]string, error) {
	locked, err := lockedPackages(ctx, lock, packages)

	return choose(locked, err, packages, layer)
}

// choose returns locked, what a lock holds of packages, or, when err says the
// lock is stale or locked would move a package of layer, packages themselves,
// as installed says.
func choose(locked []string, err error, packages, layer []string) ([]string, error) {
	if err == nil {
		if moved := moves(layer, locked); len(moved) > 0 {
			err = fmt.Errorf("%s would move %s of the build base: %w",
				lockFile, strings.Join(moved, ", "), errStalePackageLock)
		}
	}

	if errors.Is(err, errStalePackageLock) {
		fmt.Fprintf(os.Stderr, "%v; installing %s unlocked\n", err, strings.Join(packages, " "))

		return packages, nil
	}

	return locked, err
}

// apkCache is where apk keeps the packages it downloads.
const apkCache = "/var/cache/apk"

// cached returns the pinned wolfi-base image with the apk cache shared by every
// install mounted, locked, so two installs never write it at once.
func cached(ctx context.Context) (*dagger.Container, error) {
	base, err := pinned(baseSetter)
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
// build time. A lock resolved for other pins installs the layer as baseLayer
// says. With lock, the lock PackageLock returns for the packages, so do the
// packages on top, and they move no package of the layer. A lock resolved for
// other pins installs the packages as installed says.
func (*Wolfi) BuildBase(
	ctx context.Context,
	// +optional
	packages []string,
	// +optional
	lock *dagger.File,
) (*dagger.Container, error) {
	layer, err := buildBaseLayer(ctx)
	if err != nil {
		return nil, err
	}

	ctr, err := cached(ctx)
	if err != nil {
		return nil, err
	}

	ctr = add(ctr, layer)

	if lock != nil {
		if packages, err = installed(ctx, lock, packages, layer); err != nil {
			return nil, err
		}
	}

	return uncached(add(ctr, packages)), nil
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
const baseSetter = wolfios.BaseSetter
