// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package install installs on a Linux host, with no apk and no container, the
// tools whose modules install them from a Wolfi package. It takes the binary out
// of the package the module's lock names, so it is the one the module runs.
//
// It is a Go module of its own, so what only reads Wolfi's pins does not
// depend on what reads its packages.
//
// It rests on wolfios, apk-tools' locked, the pins, and the host's runner.
package install

import (
	"bytes"
	"context"
	"debug/elf"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"runtime"
	"slices"
	"strings"

	"chainguard.dev/apko/pkg/build/types"

	"github.com/khrisrichardson/khres/modules/alpinelinux/apk-tools/pkg/locked"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/command"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/command/host"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/wolfi-dev/os/pkg/wolfios"
)

// LockFile is the lock of the Wolfi packages a module's env.yaml pins, beside
// it, in apko's format.
const LockFile = "apk.lock.json"

// linux is the one operating system Wolfi's packages run on.
const linux = "linux"

// Form returns Wolfi's install form for a host.Installer, by its name in a
// record, cli.InstallWolfi. It reads the pins and locks of workspace, and
// downloads with client, or fetch.RetryClient when nil.
//
// It installs nothing on a host that is not Linux, nor from a lock that does not
// hold the version its module pins, nor a binary that needs a library Wolfi has
// and the host may not.
func Form(workspace tree.Tree, client *http.Client) host.Form {
	return func(ctx context.Context, tool *command.Tool) (*host.Install, error) {
		if runtime.GOOS != linux {
			return nil, fmt.Errorf("a Wolfi package runs on Linux, not %s", runtime.GOOS)
		}

		return install(ctx, workspace, client, tool)
	}
}

// install returns how to install tool on this machine's architecture.
func install(
	ctx context.Context, workspace tree.Tree, client *http.Client, tool *command.Tool,
) (*host.Install, error) {
	from := tool.Record.Install.Wolfi
	if from == nil {
		return nil, errors.New("its record names no Wolfi package")
	}

	env, err := workspace.Contents(ctx, path.Join(tool.Module, khrespins.EnvFile))
	if err != nil {
		return nil, err
	}

	pinned, err := wolfios.Packages([]byte(env))
	if err != nil {
		return nil, err
	}

	lock, err := workspace.Contents(ctx, path.Join(tool.Module, LockFile))
	if err != nil {
		return nil, err
	}

	held, err := locked.Find(lock, from.Apk, types.ParseArchitecture(runtime.GOARCH).ToAPK())
	if err != nil {
		return nil, err
	}

	if at := held.Name + "=" + held.Version; !slices.Contains(pinned, at) {
		return nil, fmt.Errorf("its lock holds %s, and its pins are %s: write its lock again",
			at, strings.Join(pinned, ", "))
	}

	file := strings.TrimPrefix(from.BinPath, "/")

	return &host.Install{
		Key: held.Checksum + " " + file,
		Contents: func(ctx context.Context) ([]byte, error) {
			p, err := locked.Open(ctx, client, held)
			if err != nil {
				return nil, err
			}

			contents, err := fs.ReadFile(p, file)
			if err = errors.Join(err, p.Close()); err != nil {
				return nil, fmt.Errorf("read %s from the package %s: %w", file, held.Name, err)
			}

			return contents, alone(contents)
		},
	}, nil
}

// alone fails unless binary runs with no library of the system's: one that
// names an interpreter is loaded with the libraries it needs, which on this
// host are not Wolfi's.
func alone(binary []byte) error {
	f, err := elf.NewFile(bytes.NewReader(binary))
	if err != nil {
		return fmt.Errorf("read the binary: %w", err)
	}

	for _, p := range f.Progs {
		if p.Type == elf.PT_INTERP {
			return errors.New("it is linked with Wolfi's libraries, which the host does not have")
		}
	}

	return nil
}
