// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"path"
	"path/filepath"
	"strings"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/function"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/skip"
	mdtable "github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/markdown/table"
	daggertoml "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/dagger/toml"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	attributesdirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/attributes/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/region"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"

	"dagger/dagger-generate/internal/dagger"
)

// markdowns matches the Markdown files.
const markdowns = "**/*.md"

// The regions Docs fills.
const (
	checks     = "checks"
	generators = "generators"
)

// directives are the directives of the functions each region lists.
var directives = map[string]string{
	checks:     function.Check,
	generators: function.Generate,
}

// docsFiles is what Docs reads, the workspace's modules, the Markdown files and
// .gitattributes, which says which are generated, and writes: its regions of
// the Markdown files.
var docsFiles = declaration.Files{
	Inputs: append(
		[]string{declaration.AttributesFiles, markdowns}, declaration.ModuleFiles...),
	DaggerModules: true,
	Outputs: []declaration.Output{{
		Kind: declaration.Shared, Paths: []string{markdowns},
		Part: declaration.Regions(checks, generators),
	}},
}

// Docs lists the workspace's checks and generators in its Markdown files.
//
// It writes a table of each between the lines <!-- BEGIN checks --> and
// <!-- END checks -->, or generators in place of checks, of any hand-written
// Markdown file: a table goes where its reader is. It changes nothing else, and
// adds no markers, so a file without them stays as written.
//
// A table lists the functions of the modules in its file's directory and
// below, and at the workspace's root those of every module, whatever
// dagger.toml skips: what a module holds does not depend on what one workspace
// runs. Each row is what Dagger shows for the function, the first line of its
// doc, and links to where Go declares it. The stale checks of the generators
// share one row. A table is laid out as Prettier does. Its stale check fails
// when a table no longer matches the modules.
// +generate
func (*DaggerGenerate) Docs(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, docsFiles, &cs, &err)

	source := docsFiles.Source(ws)

	files, err := attributesdirectory.Authored(ctx, source, markdowns)
	if err != nil {
		return nil, err
	}

	var w *listing

	out := source

	for _, file := range files {
		contents, err := source.File(file).Contents(ctx)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", file, err)
		}

		written, err := region.Splice(contents, func(name string) (body string, ok bool, err error) {
			directive, ok := directives[name]
			if !ok {
				return "", false, nil
			}
			// Dagger loads every module to list its functions, so a workspace
			// with no region to fill does not wait for it.
			if w == nil {
				if w, err = listed(ctx, ws, source, docsFiles); err != nil {
					return "", false, err
				}
			}

			body, err = w.table(ctx, path.Dir(file), name, w.marked[directive])

			return body, true, err
		})
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}

		if written != contents {
			out = out.WithNewFile(file, written)
		}
	}

	return out.Changes(source), nil
}

// listing is the functions of a workspace's modules that Docs lists.
type listing struct {
	// marked are the functions with each directive.
	marked map[string][]function.Function
	// modules are the directories of the workspace's own modules, by name.
	modules      map[string]string
	declarations *function.Declarations
}

// listed reads the functions of the modules of ws, whose files are source, by
// what files declares.
func listed(
	ctx context.Context, ws *dagger.Workspace, source *dagger.Directory, files declaration.Files,
) (*listing, error) {
	config, err := source.File(declaration.Config).Contents(ctx)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", declaration.Config, err)
	}

	modules, err := daggertoml.Modules(config)
	if err != nil {
		return nil, err
	}

	skipped, err := skip.Skipped(ctx, files.Workspace(ws))
	if err != nil {
		return nil, err
	}

	marked := map[string][]function.Function{}

	for _, directive := range directives {
		marked[directive], err = function.Marked(ctx, files.Artifacts(ws), skipped, directive)
		if err != nil {
			return nil, err
		}
	}

	return &listing{
		marked, modules,
		function.NewDeclarations(treedirectory.Tree{Directory: source}, modules),
	}, nil
}

// table returns the table of those of marked, called name together, that a
// Markdown file in dir lists. It fails when no module lies in dir: the table
// could never list one.
func (w *listing) table(
	ctx context.Context, dir, name string, marked []function.Function,
) (string, error) {
	in := w.in(dir)
	if len(in) == 0 && dir != "." {
		return "", fmt.Errorf("no module lies in %s; remove the region's BEGIN and END lines", dir)
	}

	var rows [][]string

	n, stale := 0, false

	for _, f := range marked {
		if dir != "." && !in[f.Module()] {
			continue
		}

		n++

		if strings.HasSuffix(f.Name, function.StaleSuffix) {
			stale = true

			continue
		}

		cell := "`" + f.Name + "`"

		at, ok, err := w.declarations.Of(ctx, f.Name)
		if err != nil {
			return "", err
		}

		if ok {
			if cell, err = mdtable.Link(dir, cell, at.File, at.Line); err != nil {
				return "", err
			}
		}

		rows = append(rows, []string{cell, mdtable.Cell(strings.TrimSuffix(f.Summary, "."))})
	}

	if stale {
		rows = append(rows, []string{
			"`<generator>" + function.StaleSuffix + "`",
			"Fails when the generator would change a committed file",
		})
	}

	return mdtable.Folded(
		mdtable.Write([]string{headers[name], "What it does"}, rows), fmt.Sprintf("%d %s", n, name),
	), nil
}

// headers are the headers of the column that names a function, by region.
var headers = map[string]string{checks: "Check", generators: "Generator"}

// in returns the names of the workspace's own modules that lie in dir or below.
func (w *listing) in(dir string) map[string]bool {
	out := map[string]bool{}

	for name, module := range w.modules {
		if rel, err := filepath.Rel(dir, module); err == nil && filepath.IsLocal(rel) {
			out[name] = true
		}
	}

	return out
}
