// Package main is a Dagger module that runs golangci-lint in every Go module of
// the workspace, with the workspace's configuration.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"

	"dagger.io/dagger/core"
	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/module"
	"github.com/khrisrichardson/khres/modules/golangci/golangci-lint/pkg/configuration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/collection"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"

	"dagger/golangci-lint-validate/internal/dagger"
	golangcilint "dagger/golangci-lint-validate/internal/dagger/clients/golangci-lint"
)

// GolangciLintValidate lints the workspace's Go modules.
type GolangciLintValidate struct {
	// Private names the modules asked of no public host, as GOPRIVATE does.
	Private string
	// PrivateModules are the private modules the caller gives, if any.
	PrivateModules *dagger.Directory
	// ModuleProxy says where the other modules are read, as GOPROXY does.
	ModuleProxy string
	// ChecksumDatabase is the one they are checked by, as GOSUMDB names it.
	ChecksumDatabase string
}

// New returns the checks.
func New(
	// The Go modules to ask no public host about, a value of GOPRIVATE, such as
	// example.com/team: the one the update policy states, when it does.
	// +optional
	private string,
	// Those modules, laid out as a Go module proxy serves them, so that the check
	// needs no access to their hosts. One that is not there is fetched from its own.
	// +optional
	privateModules *dagger.Directory,
	// Where to read the other modules, a value of GOPROXY, such as
	// https://go.example.com/mirror: the one the update policy states, when it does.
	// +optional
	moduleProxy string,
	// The checksum database to check them by, a value of GOSUMDB: the one the update
	// policy states, when it does.
	// +optional
	checksumDatabase string,
) *GolangciLintValidate {
	return &GolangciLintValidate{
		Private: private, PrivateModules: privateModules,
		ModuleProxy: moduleProxy, ChecksumDatabase: checksumDatabase,
	}
}

// modulesFiles is what the lint of each Go module reads: golangci-lint's
// configurations, and the module's Go packages and those they import of the
// modules it replaces, which module.Packages finds.
var modulesFiles = declaration.Files{
	Inputs:     []string{configuration.Files},
	Collection: module.Packages,
}

// Modules returns the workspace's Go modules, each linted by a check of its
// own that holds the files it lints.
func (v *GolangciLintValidate) Modules(
	ctx context.Context, ws *dagger.Workspace,
) (*GoModules, error) {
	paths, root, err := collection.Root(ctx, ws, modulesFiles)
	if err != nil {
		return nil, err
	}

	return &GoModules{
		Paths: paths, Root: root, Private: v.Private, PrivateModules: v.PrivateModules,
		ModuleProxy: v.ModuleProxy, ChecksumDatabase: v.ChecksumDatabase,
	}, nil
}

// GoModules are the workspace's Go modules, keyed by directory.
// +collection
type GoModules struct {
	// Paths are the modules' directories, relative to the workspace.
	// +keys
	Paths []string
	// Root holds what any module's lint may read.
	Root *dagger.Directory
	// Private names the modules asked of no public host, as GOPRIVATE does.
	Private string
	// PrivateModules are the private modules the caller gives, if any.
	PrivateModules *dagger.Directory
	// ModuleProxy says where the other modules are read, as GOPROXY does.
	ModuleProxy string
	// ChecksumDatabase is the one they are checked by, as GOSUMDB names it.
	ChecksumDatabase string
}

// Module returns the Go module at path.
// +get
func (m *GoModules) Module(ctx context.Context, path string) (*GoModule, error) {
	source, err := collection.Source(ctx, m.Root, modulesFiles, path)
	if err != nil {
		return nil, err
	}

	return &GoModule{
		Path: path, Source: source, Private: m.Private, PrivateModules: m.PrivateModules,
		ModuleProxy: m.ModuleProxy, ChecksumDatabase: m.ChecksumDatabase,
	}, nil
}

// GoModule is one Go module, with the files its lint reads. It is not
// named Module, which is Dagger's own type.
type GoModule struct {
	// Path is the module's directory, relative to the workspace.
	Path string
	// Source holds golangci-lint's configuration, and the module's Go packages
	// and those they import of the modules it replaces.
	Source *dagger.Directory
	// Private names the modules asked of no public host, as GOPRIVATE does.
	Private string
	// PrivateModules are the private modules the caller gives, if any.
	PrivateModules *dagger.Directory
	// ModuleProxy says where the other modules are read, as GOPROXY does.
	ModuleProxy string
	// ChecksumDatabase is the one they are checked by, as GOSUMDB names it.
	ChecksumDatabase string
}

// Lint fails when golangci-lint reports anything in the module, or cannot run.
//
// It runs with the configuration golangci-lint finds, .golangci.yml or another
// name it reads, in the module's directory or the nearest one above it. With
// none, or one that sets nothing and gives no reason in a comment, it could not
// run, as golangci-lint would then use its defaults without a word. A run that is
// not done within that configuration's run.timeout is ended, and could not run.
// Nothing is capped. Its receipt is golangci-lint's own: what it found is the results of the SARIF
// golangci-lint writes, and what it examined is the module's packages, as go
// list names them, since golangci-lint loads packages and names no file it
// read. golangci-lint exits 1 when it reports an issue, so any other non-zero
// status, 1 with nothing found, or a report that does not read, is a run that
// could not run, never a pass.
// +check
func (m *GoModule) Lint(ctx context.Context) error {
	run := m.lintRun(ctx, "")
	outcome.Record(ctx, run)

	return outcome.Err(run)
}

// LintReport returns the SARIF 2.1.0 log of the run Lint judges, however it
// ended: clean, with findings, or could not run, which only its invocation's
// executionSuccessful tells apart. A check that passes returns nothing, so this
// is where a caller reads what a clean one examined: each package of the
// module, given, since golangci-lint does not say what it read.
func (m *GoModule) LintReport(
	ctx context.Context,
	// A value made for this one run. golangci-lint runs again for a new one, and the
	// report repeats it, as the nonce of its run's properties, so a report
	// that does is not an earlier run's.
	// +optional
	nonce string,
) (*core.File, error) {
	run := m.lintRun(ctx, nonce)
	outcome.Repeat(run, nonce)

	log, err := outcome.Log(run)
	if err != nil {
		return nil, err
	}

	return core.NewFile("lint.sarif", log), nil
}

// lintRun returns the receipt of a run of golangci-lint on the module, however
// it ended, given nonce when the caller made one.
func (m *GoModule) lintRun(ctx context.Context, nonce string) *sarif.Run {
	lint := golangcilint.New(golangcilint.GolangciLintOpts{Source: m.Source, Path: m.Path})

	version, err := lint.Pinned(ctx)
	run := outcome.NewRun("golangci-lint", version)

	if err == nil {
		err = m.examine(ctx, lint, run, nonce)
	}

	if err != nil {
		// A guard's error path is never a pass: what failed is why it could
		// not run, and the receipt says so.
		outcome.Failed(run, declaration.Explain(err))
	}

	return run
}
