// Package main is a Dagger module that runs golangci-lint in every Go module of
// the workspace, with the workspace's configuration.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/collection"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"
	"github.com/khrisrichardson/khres/modules/golang/go/pkg/module"

	"dagger/golangci-lint-validate/internal/dagger"
	golangcilint "dagger/golangci-lint-validate/internal/dagger/clients/golangci-lint"
)

// GolangciLintValidate lints the workspace's Go modules.
type GolangciLintValidate struct{}

// modulesLintFiles is what the lint of each Go module reads: golangci-lint's
// configuration, and the module's Go packages and those of the modules it
// replaces, which module.Packages finds.
var modulesLintFiles = declaration.Files{
	Inputs:     []string{".golangci.yml"},
	Collection: module.Packages,
}

// Modules returns the workspace's Go modules, each linted by a check of its
// own that holds the files it lints.
func (*GolangciLintValidate) Modules(ctx context.Context, ws *dagger.Workspace) (*Modules, error) {
	paths, root, err := collection.Root(ctx, ws, modulesLintFiles)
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
	// Root holds what any module's lint may read.
	Root *dagger.Directory
}

// Module returns the Go module at path.
// +get
func (m *Modules) Module(ctx context.Context, path string) (*GoModule, error) {
	source, err := collection.Source(ctx, m.Root, modulesLintFiles, path)
	if err != nil {
		return nil, err
	}

	return &GoModule{Path: path, Source: source}, nil
}

// GoModule is one Go module, with the files its lint reads. It is not
// named Module, which is Dagger's own type.
type GoModule struct {
	// Path is the module's directory, relative to the workspace.
	Path string
	// Source holds golangci-lint's configuration, and the module's Go packages
	// and those of the modules it replaces.
	Source *dagger.Directory
}

// Lint fails when golangci-lint reports anything in the Go module.
//
// It runs with the workspace's .golangci.yml, and nothing is capped.
// +check
func (m *GoModule) Lint(ctx context.Context) error {
	_, err := golangcilint.New(golangcilint.GolangciLintOpts{
		Source: m.Source,
		Path:   m.Path,
	}).Run().Stdout(ctx)

	return declaration.Explain(err)
}
