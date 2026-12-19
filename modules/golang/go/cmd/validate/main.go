// Package main is a Dagger module that checks the workspace's Go modules with
// the Go toolchain: their tests, with the race detector but for long ones, a
// reason beside every replace directive, and the go directive of each library
// module.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	"errors"
	"sync"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/collection"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"
	"github.com/khrisrichardson/khres/modules/golang/go/pkg/module"

	"dagger/go-validate/internal/dagger"
	gotool "dagger/go-validate/internal/dagger/clients/golang"
)

// GoValidate checks the workspace's Go modules with the Go toolchain.
type GoValidate struct{}

// modulesTestFiles is what the tests of each Go module read: the module's Go
// packages, those of the modules it replaces, and every file of its own
// module, which its tests may open as they run, as module.Tests finds them. A
// test that opens a file outside its own module finds nothing there.
var modulesTestFiles = declaration.Files{Collection: module.Tests}

// Modules returns the workspace's Go modules, each tested by a check of its
// own that holds the files its tests read.
func (*GoValidate) Modules(ctx context.Context, ws *dagger.Workspace) (*Modules, error) {
	paths, root, err := collection.Root(ctx, ws, modulesTestFiles)
	if err != nil {
		return nil, err
	}

	return &Modules{Paths: paths, Root: root}, nil
}

// Modules are the workspace's Go modules, keyed by directory.
// +collection
type Modules struct {
	// Paths are the modules' directories, relative to the workspace.
	// +keys
	Paths []string
	// Root holds what any module's tests may read.
	Root *dagger.Directory
}

// Module returns the Go module at path.
// +get
func (m *Modules) Module(ctx context.Context, path string) (*GoModule, error) {
	source, err := collection.Source(ctx, m.Root, modulesTestFiles, path)
	if err != nil {
		return nil, err
	}

	return &GoModule{Path: path, Source: source}, nil
}

// GoModule is one Go module, with the files its tests read. It is not named
// Module, which is Dagger's own type.
type GoModule struct {
	// Path is the module's directory, relative to the workspace.
	Path string
	// Source holds the module's Go packages, those of the modules it
	// replaces, and every file of its own module.
	Source *dagger.Directory
}

// Test fails when a test fails in the Go module.
//
// The tests run with the race detector and -short, and fuzz targets run their
// seed inputs. A test that skips itself under -short is a long one, and the
// race detector multiplies a long test's cost several times over, so each
// package with one also runs whole, without the race detector, beside the
// short run.
// +check
func (m *GoModule) Test(ctx context.Context) error {
	g := gotool.New(gotool.GolangOpts{Source: m.Source}).WithWorkDir(m.Path)

	long, err := longPackages(ctx, m.Source.Directory(m.Path))
	if err != nil {
		return err
	}

	runs := [][]string{{"-short", "./..."}}
	if len(long) > 0 {
		runs = append(runs, append([]string{"-race=false"}, long...))
	}

	errs := make([]error, len(runs))

	var wg sync.WaitGroup
	for i, args := range runs {
		wg.Go(func() {
			_, err := g.Test().WithExec(args).Container().Sync(ctx)
			errs[i] = declaration.Explain(err)
		})
	}

	wg.Wait()

	return errors.Join(errs...)
}
