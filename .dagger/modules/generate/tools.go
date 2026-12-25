// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	record "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"

	"dagger/generate/internal/dagger"
	"dagger/generate/tools"
)

// goPackages stands for the workspace's Go modules, each read as loading its
// packages reads it: its Go files, go.mod and go.sum, what they embed, and
// the modules its go.mod replaces with a directory. The Go module package
// registers it, which this module imports, and finds what it holds.
const goPackages = "go:module-packages"

// toolsFiles is what Tools reads, each module's record and, to tidy a
// new module, the Go packages it builds with, and writes: the files the
// templates own, beside each record; the record's layout, as it marshals the
// record again, whose install form Installs owns; those a new module starts
// from, which others own once written; and the bindings generator's output in
// a flag CLI, which has none, and the version generator's in any other, which
// has no Check to probe for, so it removes them.
var toolsFiles = declaration.Files{
	Inputs: []string{goPackages},
	Outputs: []declaration.Output{
		{
			Kind: declaration.Exclusive, Beside: "**/" + record.File,
			Paths: []string{
				tools.AttributesFile, ".gitignore", "main.go", "command.go", "bindings.go",
			},
		},
		{
			Kind: declaration.Shared, Beside: "**/" + record.File,
			Paths: []string{record.File}, Part: declaration.Layout(),
		},
		{
			Kind: declaration.Shared, Beside: "**/" + record.File,
			Paths: []string{tools.BindingsFile, tools.VersionFile}, Part: declaration.Cleanup(),
		},
		{
			Kind: declaration.Shared, Beside: "**/" + record.File,
			Paths: []string{tools.ModuleManifest, goModFile, goSumFile, tools.ProjectReadme},
			Part:  declaration.Seed(),
		},
	},
}

// Tools writes each tool module from its tool.yaml and the current templates.
//
// Tool records each module in tool.yaml, so a change to the templates
// reaches every module written from them, not only the next one. It rewrites
// the files the templates own: the Go sources, .gitignore, and a
// .gitattributes that marks each of them linguist-generated. A
// new module also gets what it starts from, which others own once written: a
// dagger-module.toml, which the SDK fills in; a go.mod and go.sum, tidied, which
// dependency updates move; and, for a project without one, a README saying what
// the tool is and how the module installs it. It leaves alone env.yaml, which
// Tool writes and the pin transformers keep current, and an npm CLI's
// package.json and package-lock.json, which its module's Lock writes, and
// overrides.json, which its Overrides writes. Its stale check fails when a
// module has drifted from its templates.
// +generate
func (*Generate) Tools(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, toolsFiles, &cs, &err)

	src, err := directory.Resolved(ctx, ws, toolsFiles)
	if err != nil {
		return nil, err
	}

	target, err := sdk()
	if err != nil {
		return nil, err
	}

	own, err := declaration.DaggerModuleDir(ctx)
	if err != nil {
		return nil, err
	}

	edits, err := tools.Edits(ctx, treedirectory.Tree{Directory: src}, target, own, tidyIn(src))
	if err != nil {
		return nil, err
	}

	return treedirectory.Edit(ctx, src, edits)
}
