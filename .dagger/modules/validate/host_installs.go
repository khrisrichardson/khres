// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"
	"golang.org/x/sync/errgroup"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/collection"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	record "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/command"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/command/host"

	// Each registers the install form it knows.
	_ "github.com/khrisrichardson/khres/modules/golang/go/pkg/install"
	_ "github.com/khrisrichardson/khres/modules/wolfi-dev/os/pkg/install"

	"dagger/validate/internal/dagger"
	"dagger/validate/internal/dagger/clients/generate"
)

// hostInstalls stands for the tool modules that show whether a host installs a CLI
// as its module does, each keyed by its directory, which reads its record, its
// pins and its lock.
const hostInstalls = "cli:host-installs"

// golangDir is the module that pins the Go every build from source uses.
const golangDir = "modules/golang/go/cmd/golang"

// hostInstallsFiles is what the check of each such tool reads: the files it is
// installed from, the pin and lock of Go, and the packages and source they name.
var hostInstallsFiles = declaration.Files{
	Inputs:     []string{golangDir + "/pinned.go", golangDir + "/apk.lock.json"},
	Collection: hostInstalls, Network: true,
}

// HostInstalls returns tool modules whose CLI a host can install with no
// container, each checked by a check of its own that holds only what says how:
// every one installed from a package, and of those built from source, which takes
// minutes, one. All of those are built by the same steps with the same Go.
func (*Validate) HostInstalls(ctx context.Context, ws *dagger.Workspace) (*HostInstalls, error) {
	paths, root, err := collection.Root(ctx, ws, hostInstallsFiles)
	if err != nil {
		return nil, err
	}

	return &HostInstalls{Paths: paths, Root: root}, nil
}

// HostInstalls are the tool modules whose CLI a host can install, keyed by
// directory.
// +collection
type HostInstalls struct {
	// Paths are the tool modules' directories, relative to the workspace.
	// +keys
	Paths []string
	// Root holds what any tool's check may read.
	Root *dagger.Directory
}

// HostInstall returns the tool module at tool, its directory.
// +get
func (h *HostInstalls) HostInstall(ctx context.Context, tool string) (*HostInstall, error) {
	source, err := collection.Source(ctx, h.Root, hostInstallsFiles, tool)
	if err != nil {
		return nil, err
	}

	return &HostInstall{Path: tool, Source: source}, nil
}

// HostInstall is one tool a host can install.
type HostInstall struct {
	// Path is the tool module's directory, relative to the workspace.
	Path string
	// Source holds the module's record, its pins and lock, and Go's.
	Source *dagger.Directory
}

// Same fails when the host would run another binary than the module does.
//
// It fails too when either could not be installed.
//
// A check's or a generator's body runs a tool in its module's container or on
// the host, and gives one verdict only if both run one tool. This installs the
// tool both ways, as the host does here in the check's own container, and
// compares the two binaries by their SHA-256. It runs neither.
//
// Its receipt examines the module's record, and finds the two that differ.
// +check
//
//nolint:daggercontrol // it finds two ways to install that differ, which no input makes so
func (h *HostInstall) Same(ctx context.Context) error {
	return keep(ctx, "validate host-installs", func(run *sarif.Run) error {
		dir, err := os.MkdirTemp("", "host-install-")
		if err != nil {
			return err
		}

		onHost, inContainer, err := h.binaries(ctx, dir)
		if removeErr := os.RemoveAll(dir); err != nil || removeErr != nil {
			return errors.Join(err, removeErr)
		}

		file := path.Join(h.Path, record.File)
		outcome.Given(run, outcome.KindFile, file)
		judge(run, sameBinaries(file, onHost, inContainer))

		return nil
	})
}

// sameBinaries returns the finding of file, the record of a tool, when the SHA-256
// of the host's binary is not that of the module's.
func sameBinaries(file, onHost, inContainer string) []checks.Finding {
	if onHost == inContainer {
		return nil
	}

	return []checks.Finding{{
		URI: file, Rule: "host-installs-another-binary",
		Message: fmt.Sprintf("the host installs a binary with the SHA-256 %s, and the module's "+
			"container runs one with %s: make the install form give the one the module does",
			onHost, inContainer),
	}}
}

// binaries installs the tool in dir, an empty directory, as the host does and as
// its module does, and returns the SHA-256 of each binary.
func (h *HostInstall) binaries(
	ctx context.Context, dir string,
) (onHost, inContainer string, err error) {
	g, ctx := errgroup.WithContext(ctx)

	g.Go(func() (err error) {
		onHost, err = h.onHost(ctx, filepath.Join(dir, "host"))

		return err
	})
	g.Go(func() (err error) {
		inContainer, err = h.inContainer(ctx, filepath.Join(dir, "module"))

		return err
	})

	err = g.Wait()

	return onHost, inContainer, err
}

// onHost returns the SHA-256 of the binary the host installs, with cache as the
// directory it keeps it in.
func (h *HostInstall) onHost(ctx context.Context, cache string) (digest string, err error) {
	workspace := treedirectory.Tree{Directory: h.Source}

	contents, err := workspace.Contents(ctx, path.Join(h.Path, record.File))
	if err != nil {
		return "", err
	}

	r, err := record.Parse(contents)
	if err != nil {
		return "", err
	}

	forms, release := host.Forms(workspace)

	defer func() { err = errors.Join(err, release()) }()

	installer := host.Installer{Cache: cache, Forms: forms}

	at, err := installer.Binary(ctx, &command.Tool{Module: h.Path, Record: r})
	if err != nil {
		return "", fmt.Errorf("install it as the host does: %w", err)
	}

	return digestOf(at)
}

// inContainer returns the SHA-256 of the binary the module installs, which it
// exports to file.
func (h *HostInstall) inContainer(ctx context.Context, file string) (string, error) {
	at, err := generate.New().InstalledBinary(h.Source, h.Path).Export(ctx, file)
	if err != nil {
		return "", fmt.Errorf("install it as its module does: %w", err)
	}

	return digestOf(at)
}

// digestOf returns the SHA-256 of the file at name, in hex.
func digestOf(name string) (digest string, err error) {
	root, err := os.OpenRoot(filepath.Dir(name))
	if err != nil {
		return "", err
	}

	defer func() { err = errors.Join(err, root.Close()) }()

	f, err := root.Open(filepath.Base(name))
	if err != nil {
		return "", err
	}

	sum := sha256.New()
	_, err = io.Copy(sum, f)

	return hex.EncodeToString(sum.Sum(nil)), errors.Join(err, f.Close())
}
