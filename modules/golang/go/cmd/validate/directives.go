// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
	"sync"

	"dagger.io/dagger/core"
	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"
	"golang.org/x/mod/modfile"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/directive"
	"github.com/khrisrichardson/khres/modules/golang/go/pkg/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	attributesdirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/attributes/directory"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"

	"dagger/go-validate/internal/dagger"
	gotool "dagger/go-validate/internal/dagger/clients/golang"
)

// directivesFiles is what Directives reads: each go.mod and go.sum, which go
// list reads a module's graph from; the Go files, whose packages say what
// another repository can import; and .gitattributes, which says which go.mod
// is generated.
var directivesFiles = declaration.Files{
	Inputs: []string{
		module.GoMods, module.GoSums, module.GoSources, declaration.AttributesFiles,
	},
}

// graphFormat is what go list -m prints of each module of a graph but the main
// one: its path and its go directive, as directive.Graph reads them.
const graphFormat = "{{if not .Main}}{{.Path}} {{.GoVersion}}{{end}}"

// goCommand is the go command, and what the name of each of its releases starts with.
const goCommand = "go"

// Directives fails when a Go module's go directive is not the one its kind calls for.
//
// A library module is one that another module of the workspace requires, or one with no
// program that has a package another repository can import. It names its floor: the
// higher of the oldest supported Go release, while the pinned toolchain is the newest,
// and the highest go directive of its graph, as go list -m reads it. A failure names
// the module whose go directive sets the floor. Every other module names the pinned
// toolchain's version.
// Its receipt examines each hand-written go.mod, and finds each go directive
// its kind does not call for, at its line, or at the go.mod that has none. A note
// names each module that counts as no library, since it has a program, though
// another repository can import packages of it.
// +check
func (v *GoValidate) Directives(ctx context.Context, ws *dagger.Workspace) error {
	run := v.directivesRun(ctx, ws, directivesFiles)
	outcome.Record(ctx, run)

	return outcome.Err(run)
}

// DirectivesReport returns the SARIF 2.1.0 log of the run Directives judges,
// however it ended: clean, with findings, or could not run, which only its
// invocation's executionSuccessful tells apart. A check that passes returns
// nothing, so this is where a caller reads what a clean one examined: each
// hand-written go.mod.
func (v *GoValidate) DirectivesReport(
	ctx context.Context,
	ws *dagger.Workspace,
	// A value made for this one run. The check runs again for a new one, and the
	// report repeats it, as the nonce of its run's properties, so a report
	// that does is not an earlier run's.
	// +optional
	nonce string,
) (*core.File, error) {
	run := v.directivesRun(ctx, ws, directivesFiles)
	outcome.Repeat(run, nonce)

	log, err := outcome.Log(run)
	if err != nil {
		return nil, err
	}

	return core.NewFile("directives.sarif", log), nil
}

// directivesRun returns the receipt of Directives, which reads what files
// declares, however it ended.
func (v *GoValidate) directivesRun(
	ctx context.Context, ws *dagger.Workspace, files declaration.Files,
) *sarif.Run {
	src := files.Source(ws)

	return receipt(ctx, "go-validate directives", func(run *sarif.Run) error {
		return directives(ctx, v.toolchain(src), src, run)
	})
}

// directives fills run with each hand-written go.mod of src, and each go
// directive its module's kind does not call for, and returns why it could not
// run, if it could not. g is the Go toolchain with src.
func directives(
	ctx context.Context, g *gotool.Golang, src *core.Directory, run *sarif.Run,
) error {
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

	repository, err := directive.Read(ctx, treedirectory.Tree{Directory: src}, mods)
	if err != nil {
		return err
	}

	libraries, err := repository.Libraries()
	if err != nil {
		return err
	}

	toolchain, err := toolchainRelease(ctx, g)
	if err != nil {
		return err
	}

	graphs, err := libraryGraphs(ctx, g, libraries)
	if err != nil {
		return err
	}

	violations, err := repository.Check(toolchain, graphs)
	if err != nil {
		return err
	}

	outcome.Reported(run, outcome.KindFile, files...)
	judge(run, "go-directive-differs", misdirected(mods, violations))
	notePrograms(run, repository.Programs)

	return nil
}

// notePrograms adds a note to run of each module of programs, by its directory, of which
// another repository can import that many packages.
func notePrograms(run *sarif.Run, programs map[string]int) {
	for _, dir := range slices.Sorted(maps.Keys(programs)) {
		run.Invocations[0].AddToolExecutionNotification(sarif.NewNotification().WithLevel("note").
			WithDescriptor(sarif.NewReportingDescriptorReference().WithID("program-with-packages")).
			WithMessage(sarif.NewTextMessage(fmt.Sprintf("%s counts as a program, so its go "+
				"directive is the pinned toolchain's, though another repository can import %d of "+
				"its packages", path.Join(dir, goMod), programs[dir]))))
	}
}

// toolchainRelease returns the release of g's Go toolchain, such as 1.27.5.
func toolchainRelease(ctx context.Context, g *gotool.Golang) (string, error) {
	printed, err := g.Ctr().WithExec([]string{goCommand, "env", "GOVERSION"}).Stdout(ctx)

	return strings.TrimPrefix(strings.TrimSpace(printed), goCommand), err
}

// misdirected returns each violation as a finding at its module's go
// directive in mods, by directory, or at its go.mod when it has none.
func misdirected(mods map[string][]byte, violations []directive.Violation) []finding {
	found := make([]finding, 0, len(violations))

	for _, v := range violations {
		file := path.Join(v.Dir, goMod)

		line := 0
		if f, err := modfile.ParseLax(file, mods[v.Dir], nil); err == nil && f.Go != nil {
			line = f.Go.Syntax.Start.Line
		}

		found = append(found, finding{file: file, line: line, message: v.Reason()})
	}

	return found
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
				WithExec([]string{goCommand, "list", "-mod=mod", "-m", "-f", graphFormat, "all"}).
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
