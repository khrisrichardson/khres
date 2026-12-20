// Package main is a Dagger module that checks the workspace's Go code, every
// prebuilt tool binary, and every pinned Wolfi package, crate and npm tool for
// known vulnerabilities, with govulncheck and through osv.dev.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/collection"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/outcome"
	"github.com/khrisrichardson/khres/modules/golang/go/pkg/module"

	"dagger/vuln-validate/internal/dagger"
	"dagger/vuln-validate/internal/dagger/clients/govulncheck"
)

// VulnValidate checks the workspace's Go modules for known vulnerabilities.
type VulnValidate struct{}

// modulesVulnerabilitiesFiles is what the check of each Go module reads: the
// module's Go packages and those of the modules it replaces, which
// module.Packages finds, and the vulnerability database, which changes with
// no change here.
var modulesVulnerabilitiesFiles = declaration.Files{
	Collection: module.Packages,
	Network:    true,
}

// Modules returns the workspace's Go modules, each checked by a check of its
// own that holds the packages its code reaches.
func (*VulnValidate) Modules(ctx context.Context, ws *dagger.Workspace) (*Modules, error) {
	paths, root, err := collection.Root(ctx, ws, modulesVulnerabilitiesFiles)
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
	// Root holds what any module's check may read.
	Root *dagger.Directory
}

// Module returns the Go module at path.
// +get
func (m *Modules) Module(ctx context.Context, path string) (*GoModule, error) {
	source, err := collection.Source(ctx, m.Root, modulesVulnerabilitiesFiles, path)
	if err != nil {
		return nil, err
	}

	return &GoModule{Path: path, Source: source}, nil
}

// GoModule is one Go module, with the packages its code reaches. It is not
// named Module, which is Dagger's own type.
type GoModule struct {
	// Path is the module's directory, relative to the workspace.
	Path string
	// Source holds the module's Go packages and those of the modules it
	// replaces.
	Source *dagger.Directory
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
// report that does not read, is a run that could not run, never a pass.
// +check
// +cache="24h"
func (m *GoModule) Vulnerabilities(ctx context.Context) error {
	scanner := govulncheck.New(govulncheck.GovulncheckOpts{Source: m.Source, Path: m.Path})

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

	outcome.Record(ctx, run)

	return outcome.Err(run)
}
