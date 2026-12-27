// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"os"
	pathpkg "path"
	"path/filepath"
	"slices"

	"dagger.io/dagger/core"

	apklocked "github.com/khrisrichardson/khres/modules/alpinelinux/apk-tools/pkg/locked"

	"dagger/wolfi/internal/dagger"
)

// The permissions of the program Binary returns, and of the copy it returns it from.
const (
	executable = 0o755
	private    = 0o600
)

// Binary returns the program at path in one of packages, for another platform's
// host to run, as lock, the lock PackageLock returns for packages, holds it.
//
// It takes the program out of the package, whose checksum the lock holds, and
// installs nothing, so the engine needs no emulation of the platform. It fails on
// a platform Wolfi builds no packages for, from a lock resolved for other pins,
// and for a program that needs Wolfi's own libraries, which a host may not have.
func (*Wolfi) Binary(
	ctx context.Context,
	// The name of the package that holds the program.
	name string,
	// The path of the program where the package installs it.
	path string,
	// The packages the lock is of, pinned as name=version.
	packages []string,
	lock *dagger.File,
	// The operating system and architecture to run it on: linux/amd64 or
	// linux/arm64.
	platform dagger.Platform,
) (*dagger.File, error) {
	if err := builds(platform); err != nil {
		return nil, err
	}

	held, err := readLock(ctx, lock)
	if err != nil {
		return nil, err
	}

	if _, err = lockedOn(ctx, &held, packages, platform); err != nil {
		return nil, err
	}

	contents, err := lock.Contents(ctx)
	if err != nil {
		return nil, err
	}

	p, err := apklocked.Find(contents, name, apkArchitecture(platform))
	if err != nil {
		return nil, err
	}

	program, err := apklocked.Binary(ctx, nil, p, path)
	if err != nil {
		return nil, err
	}

	return executableFile(pathpkg.Base(path), program)
}

// builds fails unless Wolfi builds its packages for platform.
func builds(platform core.Platform) error {
	if !slices.Contains(lockPlatforms, platform) {
		return fmt.Errorf("no Wolfi package is built for %q, only for %q", platform, lockPlatforms)
	}

	return nil
}

// executableFile returns a file name of contents that a host may run. It writes them
// to disk for the engine to read, since the engine takes a file's contents as text,
// which a program is not. The host of a function's own client is the container the
// function runs in.
func executableFile(name string, contents []byte) (*dagger.File, error) {
	dir, err := os.MkdirTemp("", "binary-")
	if err != nil {
		return nil, err
	}

	at := filepath.Join(dir, name)
	if err := os.WriteFile(at, contents, private); err != nil {
		return nil, err
	}

	return core.NewDirectory().WithFile(name, core.NewHost().File(at),
		core.DirectoryWithFileOpts{Permissions: executable}).File(name), nil
}
