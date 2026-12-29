// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/function"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/skip"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"

	"dagger/transform/docs"
	"dagger/transform/internal/dagger"
	gotool "dagger/transform/internal/dagger/clients/golang"
	"dagger/transform/internal/dagger/clients/kustomize"
	"dagger/transform/internal/dagger/clients/prettier"
	vulnvalidate "dagger/transform/internal/dagger/clients/vuln-validate"
)

// tabled are the files whose reference tables Docs writes: every README, and
// the documents of docs, such as gaps.md.
var tabled = []string{"**/README.md", "docs/*.md"}

// docsFiles is what Docs reads, which is whatever its tables describe, the
// modules' functions among them, and what it writes: the tables of every
// file of tabled, and the layout of each that holds one, which Prettier lays
// out as prettier-transform/format does.
var docsFiles = declaration.Files{
	Inputs:        declaration.AllFiles,
	DaggerModules: true,
	Outputs: []declaration.Output{
		{
			Kind: declaration.Shared, Paths: tabled, Part: declaration.Regions(
				"decisions", "dependencies", "fields", "fuzz", "library", "modules", "order", "pins",
				"plaingo", "projects", "running", "sharedfields", "sources", "transformers",
				"versions", "vulnerabilities",
			),
		},
		{Kind: declaration.Shared, Paths: tabled, Part: declaration.Layout()},
	},
}

// Docs writes the READMEs' reference tables from the code and the accepted list.
//
// The accepted
// vulnerabilities from vuln-validate, which reads the OpenVEX documents, and
// the projects from the layout: each one's modules, and its KRM function, by
// name.
// A project's README holds a modules table: each module, with what the
// summary of its package doc says it is; a running table: the commands that
// run the project, and the packages it pins, each named by its marker, with what
// moves it, which its setter says; and, for a project with Go packages others
// import, a library table: each package, with what the summary of its package
// doc says it does. Docs writes only between the markers a README holds, and adds
// none: validate/layout fails when a project's README lacks a section it can
// fill.
//
// Each row is the first line of a function's doc comment, the summary Dagger
// shows in dagger check -l and dagger generate -l, so the tables cannot drift
// from the code. A README, or a document of docs, holds a table by its name,
// between <!-- BEGIN name --> and <!-- END name --> markers, so a table goes
// where its reader is, with its links relative to that file, and Prettier lays
// out the result. Each row links to the module or the function it names,
// found with go/ast, and the longest tables are folded in a <details> element
// that counts their rows. Its stale check fails when a committed table no
// longer matches.
//
// A module's tables list every function of it, whatever this workspace's
// dagger.toml skips: a module's documentation is the module's, not one
// workspace's choice of what to run.
// +generate
func (t *Transform) Docs(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, docsFiles, &cs, &err)

	source := docsFiles.Source(ws)

	skipped, err := skip.Skipped(ctx, docsFiles.Workspace(ws))
	if err != nil {
		return nil, err
	}

	rules, err := policy.Stated(ctx, treedirectory.Tree{Directory: source})
	if err != nil {
		return nil, err
	}

	golang := t.toolchain(source, rules)

	edits, changed, err := docs.Edits(ctx, treedirectory.Tree{Directory: source}, tabled,
		answers(source, golang, docsFiles.Artifacts(ws), skipped))
	if err != nil {
		return nil, err
	}

	if len(changed) == 0 {
		return source.Changes(source), nil
	}

	tables, err := treedirectory.Edit(ctx, source, edits)
	if err != nil {
		return nil, err
	}

	written := source.WithChanges(tables)
	// Prettier lays out only the READMEs with tables: the other Markdown files
	// are prettier-transform/format's, whose stale check reports them.
	written = written.WithChanges(prettier.New(prettier.PrettierOpts{
		Source: written, Args: append([]string{"--write"}, changed...),
	}).Changes())

	return written.Changes(source), nil
}

// answers returns what the tables of source ask of Dagger: the functions
// among artifacts, with those skipped, which the workspace's configuration
// leaves out of them, the KRM functions, the packages of a Go module and the
// accepted vulnerabilities. golang is the Go toolchain with source.
func answers(
	source *dagger.Directory, golang *gotool.Golang, artifacts *dagger.Artifacts,
	skipped []skip.Function,
) *docs.Answers {
	return &docs.Answers{
		Functions: func(ctx context.Context, directive string) ([]function.Function, error) {
			return function.Marked(ctx, artifacts, skipped, directive)
		},
		KRMFunctions: func(ctx context.Context) ([]docs.KRMFunction, error) {
			return krmFunctions(ctx, source)
		},
		Packages: func(ctx context.Context, dir string) (string, error) {
			return golang.WithWorkDir(dir).Ctr().
				WithExec([]string{"go", "list", "-deps", "-test", "-json", "./..."}).
				Stdout(ctx)
		},
		Accepted: func(ctx context.Context) (string, error) {
			return vulnvalidate.New().Accepted(ctx, source)
		},
	}
}

// krmFunctions returns the KRM functions the kustomize module finds in source,
// in the order they run.
func krmFunctions(ctx context.Context, source *dagger.Directory) ([]docs.KRMFunction, error) {
	found, err := kustomize.New().Functions(ctx, source)
	if err != nil {
		return nil, err
	}

	out := make([]docs.KRMFunction, len(found))

	for i := range found {
		if out[i], err = krmFunction(ctx, &found[i]); err != nil {
			return nil, err
		}
	}

	return out, nil
}

// krmFunction returns fn as the docs show it.
func krmFunction(
	ctx context.Context, fn *kustomize.KustomizeKrmFunction,
) (docs.KRMFunction, error) {
	f := docs.KRMFunction{Pins: fn}

	for _, field := range []struct {
		to   *string
		read func(context.Context) (string, error)
	}{{&f.Module, fn.Name}, {&f.Root, fn.Root}, {&f.Main, fn.Main}, {&f.API, fn.API}} {
		value, err := field.read(ctx)
		if err != nil {
			return f, err
		}

		*field.to = value
	}

	var err error

	f.After, err = fn.After(ctx)

	return f, err
}
