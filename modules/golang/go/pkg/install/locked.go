// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package install

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"chainguard.dev/apko/pkg/lock"

	"github.com/khrisrichardson/khres/modules/alpinelinux/apk-tools/pkg/locked"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	wolfi "github.com/khrisrichardson/khres/modules/wolfi-dev/os/pkg/install"
)

// What Wolfi's Go package is named, alone or with a minor version after it, as
// go-1.27, and the directory it puts Go in.
const (
	goPackage   = "go"
	goDirectory = "usr/lib/go"
)

// Locked is the Go of a module that takes it from Wolfi: the one its lock names,
// unpacked where it is used, with no apk and no container.
type Locked struct {
	client *http.Client
	held   *lock.LockPkg

	mu sync.Mutex
	// dir is where it is unpacked, once it is.
	dir string
}

// LockedGo returns the Go that module, a directory of workspace, pins and locks.
// It is downloaded with client, or fetch.RetryClient when nil, the first time it
// is asked for. The caller closes it when it builds no more.
func LockedGo(
	ctx context.Context, workspace tree.Tree, client *http.Client, module string,
) (*Locked, error) {
	held, err := wolfi.Locked(ctx, workspace, module, isGo)
	if err != nil {
		return nil, fmt.Errorf("find Go: %w", err)
	}

	return &Locked{client: client, held: held}, nil
}

// isGo reports whether name is that of Wolfi's Go package.
func isGo(name string) bool {
	return name == goPackage || strings.HasPrefix(name, goPackage+"-")
}

// Toolchain returns l as what builds a Source, by the checksum of its package.
func (l *Locked) Toolchain() Toolchain {
	return Toolchain{Key: l.held.Checksum, Go: l.command}
}

// Close removes l. A build that asks for it again unpacks it again.
func (l *Locked) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.dir == "" {
		return nil
	}

	err := os.RemoveAll(l.dir)
	if err == nil {
		l.dir = ""
	}

	return err
}

// command returns the path of l's go command, and unpacks l the first time.
func (l *Locked) command(ctx context.Context) (string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.dir == "" {
		dir, err := l.unpack(ctx)
		if err != nil {
			return "", err
		}

		l.dir = dir
	}

	return filepath.Join(l.dir, "bin", "go"), nil
}

// unpack returns a new directory that holds l, or none when it fails.
func (l *Locked) unpack(ctx context.Context) (dir string, err error) {
	from, err := locked.Open(ctx, l.client, l.held)
	if err != nil {
		return "", err
	}

	defer func() { err = errors.Join(err, from.Close()) }()

	dir, err = os.MkdirTemp("", "go-")
	if err != nil {
		return "", err
	}

	err = from.Unpack(goDirectory, dir)
	if err != nil {
		return "", errors.Join(fmt.Errorf("unpack Go: %w", err), os.RemoveAll(dir))
	}

	return dir, nil
}
