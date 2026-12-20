// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"
	"sync"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"
	attributesdirectory "github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/git/attributes/directory"
	"github.com/khrisrichardson/khres/modules/golang/go/pkg/directive"
	"github.com/khrisrichardson/khres/modules/golang/go/pkg/module"

	"dagger/go-validate/internal/dagger"
	gotool "dagger/go-validate/internal/dagger/clients/golang"
)

// directivesFiles is what Directives reads: each go.mod and go.sum, which go
// list reads a module's graph from, and .gitattributes, which says which are
// generated.
var directivesFiles = declaration.Files{
	Inputs: []string{module.GoMods, module.GoSums, declaration.Attributes},
}

// graphFormat is what go list -m prints of each module of a graph but the main
// one: its path and its go directive, as directive.Graph reads them.
const graphFormat = "{{if not .Main}}{{.Path}} {{.GoVersion}}{{end}}"

// Directives fails when a Go module's go directive is not the one its kind calls for.
//
// A library module, one another module of the workspace requires, names its
// floor: the higher of the oldest supported Go release, while the pinned
// toolchain is the newest, and the highest go directive of its graph, as go
// list -m reads it. A failure names the module whose go directive sets the
// floor. Every other module names the pinned toolchain's version.
// +check
func (*GoValidate) Directives(ctx context.Context, ws *dagger.Workspace) error {
	src := directivesFiles.Source(ws)

	files, err := attributesdirectory.Authored(ctx, src, module.GoMods)
	if err != nil {
		return err
	}

	mods := make(map[string][]byte, len(files))

	for _, file := range files {
		contents, readErr := src.File(file).Contents(ctx)
		if readErr != nil {
			return fmt.Errorf("read %s: %w", file, readErr)
		}

		mods[path.Dir(file)] = []byte(contents)
	}

	libraries, err := directive.Libraries(mods)
	if err != nil {
		return err
	}

	if len(libraries) == 0 {
		return errors.New("no go.mod is required by another, so no library module was checked")
	}

	g := gotool.New(gotool.GolangOpts{Source: src})

	toolchain, err := g.Ctr().WithExec([]string{"go", "env", "GOVERSION"}).Stdout(ctx)
	if err != nil {
		return err
	}

	graphs, err := libraryGraphs(ctx, g, libraries)
	if err != nil {
		return err
	}

	violations, err := directive.Check(mods, strings.TrimSpace(toolchain), graphs)
	if err != nil {
		return err
	}

	errs := make([]error, len(violations))
	for i, v := range violations {
		errs[i] = errors.New(v.String())
	}

	return errors.Join(errs...)
}

// libraryGraphs returns the graph of each library module, by its directory, as
// go list -m reads it in g's source, all at once.
func libraryGraphs(
	ctx context.Context, g *gotool.Golang, libraries []string,
) (map[string][]directive.Requirement, error) {
	lists := make([]string, len(libraries))
	errs := make([]error, len(libraries))

	var wg sync.WaitGroup
	for i, dir := range libraries {
		wg.Go(func() {
			lists[i], errs[i] = g.WithWorkDir(dir).Ctr().
				WithEnvVariable("GOWORK", "off").
				WithExec([]string{"go", "list", "-mod=mod", "-m", "-f", graphFormat, "all"}).
				Stdout(ctx)
			if errs[i] != nil {
				errs[i] = fmt.Errorf("%s: %w", dir, declaration.Explain(errs[i]))
			}
		})
	}

	wg.Wait()

	if err := errors.Join(errs...); err != nil {
		return nil, err
	}

	graphs := make(map[string][]directive.Requirement, len(libraries))
	for i, dir := range libraries {
		graphs[dir] = directive.Graph(lists[i])
	}

	return graphs, nil
}
