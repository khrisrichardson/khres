// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	pkglock "chainguard.dev/apko/pkg/lock"
	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"

	"dagger/wolfi/internal/dagger"
)

// PackageLock returns the lock of packages, pinned as name=version, for a
// module that installs them with Container or BuildBase, in apko's lock
// format, as Lock writes the build base's.
//
// The lock holds the closure of the packages on the pinned wolfi-base, for each
// architecture Wolfi builds, resolved as Lock resolves the build base's. Of
// each package the build base's lock holds, it keeps that version, so the
// packages install on the build base without moving any it holds. Of the rest,
// it keeps the version previous, the lock it returned before, holds, so a lock
// moves only where a pin moved. Its checksum is that of the pinned wolfi-base,
// the build base's lock and the packages, so a move of any of them makes the
// lock stale.
//
// A generator passes basePins and baseLock, this module's env.yaml and
// apk.lock.json as its workspace holds them, and the lock is resolved from
// them rather than from this module's own source: a reconcile that moves them
// changes the workspace as it runs, and every caller's lock follows them in
// the same run. Without them, it reads this module's own.
func (*Wolfi) PackageLock(
	ctx context.Context,
	packages []string,
	// +optional
	previous *dagger.File,
	// This module's env.yaml, which pins wolfi-base, as the caller's workspace
	// holds it.
	// +optional
	basePins *dagger.File,
	// This module's apk.lock.json, the build base's lock, as the caller's
	// workspace holds it.
	// +optional
	baseLock *dagger.File,
) (*dagger.File, error) {
	var held pkglock.Lock

	if previous != nil {
		var err error
		if held, err = readLock(ctx, previous); err != nil {
			return nil, err
		}
	}

	base, layer, err := buildBase(ctx, basePins, baseLock)
	if err != nil {
		return nil, err
	}

	lock, err := resolveLock(ctx, base, packages, packagesChecksum(base, &layer, packages),
		func(arch string) map[string]string { return heldVersions(&held, &layer, arch) })
	if err != nil {
		return nil, err
	}

	contents, err := marshalLock(&lock)
	if err != nil {
		return nil, err
	}

	return core.NewDirectory().WithNewFile(lockFile, string(contents)).File(lockFile), nil
}

// buildBase returns the pinned wolfi-base and the build base's lock, from
// basePins and baseLock when given, and otherwise from this module's own
// env.yaml and lock.
func buildBase(
	ctx context.Context, basePins, baseLock *dagger.File,
) (string, pkglock.Lock, error) {
	env := envFile

	if basePins != nil {
		contents, err := basePins.Contents(ctx)
		if err != nil {
			return "", pkglock.Lock{}, err
		}

		env = []byte(contents)
	}

	base, err := pins.Pinned(env, baseSetter)
	if err != nil {
		return "", pkglock.Lock{}, err
	}

	var layer pkglock.Lock
	if baseLock == nil {
		layer, err = ownLock(ctx)
	} else {
		layer, err = readLock(ctx, baseLock)
	}

	return base, layer, err
}

// heldVersions returns the version of each package to keep in a lock for
// arch, by name: that of the build base's lock, layer, and of a package it
// does not hold, that of previous.
func heldVersions(previous, layer *pkglock.Lock, arch string) map[string]string {
	versions := lockedFor(previous, arch)
	maps.Copy(versions, lockedFor(layer, arch))

	return versions
}

// packagesChecksum returns the checksum of what a lock of packages is resolved
// from: the pinned wolfi-base, base, the build base's lock, layer, and the
// packages, as name=version, written as apko writes a lock's checksum.
func packagesChecksum(base string, layer *pkglock.Lock, packages []string) string {
	var built string
	if layer.Config != nil {
		built = layer.Config.DeepChecksum
	}

	lines := slices.Concat([]string{baseSetter + ":" + base, lockFile + ":" + built}, packages)
	sum := sha256.Sum256([]byte(strings.Join(lines, "\n")))

	return "sha256-" + base64.StdEncoding.EncodeToString(sum[:])
}

// errStalePackageLock is the error for a module's lock of its packages that
// was resolved for other pins than its own, wolfi-base's or the build base's.
var errStalePackageLock = errors.New(lockFile + " was resolved for other pins: " +
	"run the wolfi-lock generator of the module that installs the packages")

// lockedPackages returns what lock, a module's lock of packages, holds for the
// default platform, as the name=version apk add takes, once it checks the lock
// was resolved for the pins as they are.
func lockedPackages(ctx context.Context, lock *dagger.File, packages []string) ([]string, error) {
	held, err := readLock(ctx, lock)
	if err != nil {
		return nil, err
	}

	platform, err := core.DefaultPlatform(ctx)
	if err != nil {
		return nil, fmt.Errorf("resolve default platform: %w", err)
	}

	return lockedOn(ctx, &held, packages, platform)
}

// lockedOn returns what lockedPackages does, of held, a module's lock of packages,
// and for platform.
func lockedOn(
	ctx context.Context, held *pkglock.Lock, packages []string, platform core.Platform,
) ([]string, error) {
	base, err := pins.Pinned(envFile, baseSetter)
	if err != nil {
		return nil, err
	}

	layer, err := ownLock(ctx)
	if err != nil {
		return nil, err
	}

	return locked(held, apkArchitecture(platform), packagesChecksum(base, &layer, packages),
		packages, errStalePackageLock)
}

// moves returns each package of packages that layer holds at another version,
// both as name=version: those an apk add of packages on the build base would
// move.
func moves(layer, packages []string) []string {
	versions := map[string]string{}

	for _, pin := range layer {
		name, version, _ := strings.Cut(pin, "=")
		versions[name] = version
	}

	var out []string

	for _, pin := range packages {
		name, version, _ := strings.Cut(pin, "=")
		if was, ok := versions[name]; ok && was != version {
			out = append(out, pin)
		}
	}

	return out
}
