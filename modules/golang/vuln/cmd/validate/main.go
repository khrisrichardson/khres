// Package main is a Dagger module that checks the workspace's Go code, every
// prebuilt tool binary, and every pinned Wolfi package, crate and npm tool for
// known vulnerabilities, with govulncheck and through osv.dev.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"

	"dagger.io/dagger/core"
	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/collection"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"

	"dagger/vuln-validate/internal/dagger"
	gotool "dagger/vuln-validate/internal/dagger/clients/golang"
	"dagger/vuln-validate/internal/dagger/clients/govulncheck"
)

// VulnValidate checks the workspace's Go modules for known vulnerabilities.
type VulnValidate struct {
	// Database is the vulnerability database the caller gives, if any.
	Database *dagger.Directory
	// Private names the modules asked of no public host, as GOPRIVATE does.
	Private string
	// PrivateModules are the private modules the caller gives, if any.
	PrivateModules *dagger.Directory
	// ModuleProxy says where the other modules are read, as GOPROXY does.
	ModuleProxy string
	// ChecksumDatabase is the one they are checked by, as GOSUMDB names it.
	ChecksumDatabase string
}

// New returns the checks, scanning with database when one is given.
func New(
	// The Go vulnerability database govulncheck scans with, so that a scan's
	// verdict follows what the caller pins: a directory laid out as
	// https://go.dev/security/vuln/database#api describes, or the data/osv
	// directory of https://github.com/golang/vulndb. Without one it asks
	// vuln.go.dev, and the verdict follows the day too. The checks of packages,
	// crates and npm tools read osv.dev either way.
	// +optional
	database *dagger.Directory,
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
) *VulnValidate {
	return &VulnValidate{
		Database: database, Private: private, PrivateModules: privateModules,
		ModuleProxy: moduleProxy, ChecksumDatabase: checksumDatabase,
	}
}

// modulesFiles is what the check of each Go module reads: the
// module's Go packages and those they import of the modules it replaces, which
// module.Packages finds, and the vulnerability database, which changes with
// no change here unless the caller pins one.
var modulesFiles = declaration.Files{
	Collection: module.Packages,
	Network:    true,
}

// Modules returns the workspace's Go modules, each checked by a check of its
// own that holds the packages its code reaches.
func (v *VulnValidate) Modules(ctx context.Context, ws *dagger.Workspace) (*GoModules, error) {
	paths, root, err := collection.Root(ctx, ws, modulesFiles)
	if err != nil {
		return nil, err
	}

	return &GoModules{
		Paths: paths, Root: root, Database: v.Database,
		Private: v.Private, PrivateModules: v.PrivateModules,
		ModuleProxy: v.ModuleProxy, ChecksumDatabase: v.ChecksumDatabase,
	}, nil
}

// GoModules are the workspace's Go modules, keyed by directory.
// +collection
type GoModules struct {
	// Paths are the modules' directories, relative to the workspace.
	// +keys
	Paths []string
	// Root holds what any module's check may read.
	Root *dagger.Directory
	// Database is the vulnerability database the caller gives, if any.
	Database *dagger.Directory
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
		Path: path, Source: source, Database: m.Database,
		Private: m.Private, PrivateModules: m.PrivateModules,
		ModuleProxy: m.ModuleProxy, ChecksumDatabase: m.ChecksumDatabase,
	}, nil
}

// GoModule is one Go module, with the packages its code reaches. It is not
// named Module, which is Dagger's own type.
type GoModule struct {
	// Path is the module's directory, relative to the workspace.
	Path string
	// Source holds the module's Go packages and those they import of the
	// modules it replaces.
	Source *dagger.Directory
	// Database is the vulnerability database the caller gives, if any.
	Database *dagger.Directory
	// Private names the modules asked of no public host, as GOPRIVATE does.
	Private string
	// PrivateModules are the private modules the caller gives, if any.
	PrivateModules *dagger.Directory
	// ModuleProxy says where the other modules are read, as GOPROXY does.
	ModuleProxy string
	// ChecksumDatabase is the one they are checked by, as GOSUMDB names it.
	ChecksumDatabase string
}

// Vulnerabilities fails when the module's code reaches a known vulnerability.
//
// It fails too when govulncheck could not tell.
//
// govulncheck reports only the vulnerabilities the module's code actually
// reaches. Its receipt is govulncheck's own SARIF: what it found is each
// vulnerability whose symbol the code calls, which govulncheck marks an error,
// and what it examined is the module's packages, as go list names them. With
// SARIF govulncheck exits 0 whatever it finds, so any other status, or a
// report that does not read, is a run that could not run, never a pass. So is
// a database given that is not one.
// +check
// +cache="24h"
func (m *GoModule) Vulnerabilities(ctx context.Context) error {
	run := m.vulnerabilitiesRun(ctx, "")
	outcome.Record(ctx, run)

	return outcome.Err(run)
}

// VulnerabilitiesReport returns the SARIF 2.1.0 log of the run Vulnerabilities
// judges, however it ended: clean, with findings, or could not run, which only
// its invocation's executionSuccessful tells apart. A check that passes returns
// nothing, so this is where a caller reads what a clean one examined: each
// package of the module, given, since govulncheck does not say what it read.
// Its tool's driver has govulncheck's own properties, which name the
// vulnerability database it used and when that was last modified, if it says,
// and the digest of the one the caller gave.
// +cache="24h"
func (m *GoModule) VulnerabilitiesReport(
	ctx context.Context,
	// A value made for this one run. govulncheck runs again for a new one, and the
	// report repeats it, as the nonce of its run's properties, so a report
	// that does is not an earlier run's.
	// +optional
	nonce string,
) (*core.File, error) {
	run := m.vulnerabilitiesRun(ctx, nonce)
	outcome.Repeat(run, nonce)

	log, err := outcome.Log(run)
	if err != nil {
		return nil, err
	}

	return core.NewFile("vulnerabilities.sarif", log), nil
}

// vulnerabilitiesRun returns the receipt of a run of govulncheck on the module,
// however it ended, given nonce when the caller made one.
func (m *GoModule) vulnerabilitiesRun(ctx context.Context, nonce string) *sarif.Run {
	scanner := govulncheck.New(govulncheck.GovulncheckOpts{Source: m.Source, Path: m.Path})

	// govulncheck runs in the Go toolchain's container, which is given the
	// modules, so it downloads none.
	g := gotool.New(gotool.GolangOpts{Source: m.Source}).WithWorkDir(m.Path).
		WithPrivate(gotool.GolangWithPrivateOpts{Patterns: m.Private, Modules: m.PrivateModules}).
		WithModuleProxy(gotool.GolangWithModuleProxyOpts{
			Proxy: m.ModuleProxy, ChecksumDatabase: m.ChecksumDatabase,
		})
	ctr := g.WithCtr(scanner.Ctr()).WithModules(g.Modules()).Ctr()
	scanner = scanner.WithCtr(declaration.WithNonce(ctr, nonce))

	version, err := scanner.Pinned(ctx)
	run := outcome.NewRun("govulncheck", version)

	if err == nil {
		err = m.scan(ctx, scanner, run)
	}

	if err != nil {
		// A guard's error path is never a pass: what failed is why it could
		// not run, and the receipt says so.
		outcome.Failed(run, declaration.Explain(err))
	}

	return run
}
