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
	"strings"

	"chainguard.dev/apko/pkg/build/types"
	"chainguard.dev/apko/pkg/lock"

	"github.com/khrisrichardson/khres/modules/alpinelinux/apk-tools/pkg/locked"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"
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

//nolint:gochecknoinits // an owner registers its form in init, as a database/sql driver does
func init() {
	host.RegisterForm(cli.InstallWolfi, func(workspace tree.Tree) (host.Form, func() error) {
		return Form(workspace, nil), func() error { return nil }
	})
}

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

	held, err := Locked(ctx, workspace, tool.Module, func(name string) bool {
		return name == from.Apk
	})
	if err != nil {
		return nil, err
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

// Locked returns what the lock of module, a directory of workspace, holds for
// this machine's architecture of the one Wolfi package module pins whose name is
// wanted. module pins the packages its YAML and Go files mark, as pins.MarkedIn
// reads them. It fails when module pins none or several, and when its lock does
// not hold the version it pins.
func Locked(
	ctx context.Context, workspace tree.Tree, module string, wanted func(name string) bool,
) (*lock.LockPkg, error) {
	marked, err := khrespins.MarkedIn(ctx, workspace, module)
	if err != nil {
		return nil, err
	}

	var pinned, found []string

	name := ""

	for i := range marked {
		of, ok := wolfios.Pinned(&marked[i])
		if !ok {
			continue
		}

		pin := of + "=" + marked[i].Version
		pinned = append(pinned, pin)

		if wanted(of) {
			name, found = of, append(found, pin)
		}
	}

	if len(found) != 1 {
		return nil, fmt.Errorf("%s pins %q, of which %d are the package: want one",
			module, pinned, len(found))
	}

	contents, err := workspace.Contents(ctx, path.Join(module, LockFile))
	if err != nil {
		return nil, err
	}

	held, err := locked.Find(contents, name, types.ParseArchitecture(runtime.GOARCH).ToAPK())
	if err != nil {
		return nil, err
	}

	if at := held.Name + "=" + held.Version; at != found[0] {
		return nil, fmt.Errorf("its lock holds %s, and it pins %s: write its lock again", at, found[0])
	}

	return held, nil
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
