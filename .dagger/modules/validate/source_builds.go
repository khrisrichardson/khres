// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"path"
	"strings"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/collection"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	record "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"

	// Registers sourceBuilds, the collection, with the engine's discovery.
	_ "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/builds"

	"dagger/validate/internal/dagger"
	"dagger/validate/internal/dagger/clients/generate"
	vulnvalidate "dagger/validate/internal/dagger/clients/vuln-validate"
)

// sourceBuilds stands for the tool modules that build their CLI from source,
// each keyed by its directory, which reads its record and its pins.
const sourceBuilds = "cli:source-builds"

// stdlib is the module govulncheck names Go's standard library by.
const stdlib = "stdlib"

// unfixedID names the notification that lists the vulnerabilities a build
// reaches that no tagged release fixes.
const unfixedID = "vulnerabilities-unfixed"

// sourceBuildsFiles is what the check of each build from source reads: the
// tool module's record and the pins beside it, and the vulnerability database,
// which changes with no change here.
var sourceBuildsFiles = declaration.Files{Collection: sourceBuilds, Network: true}

// SourceBuilds returns the tool modules that build their CLI from source, each
// checked by a check of its own that holds only what says how to build it.
func (*Validate) SourceBuilds(ctx context.Context, ws *dagger.Workspace) (*SourceBuilds, error) {
	paths, root, err := collection.Root(ctx, ws, sourceBuildsFiles)
	if err != nil {
		return nil, err
	}

	return &SourceBuilds{Paths: paths, Root: root}, nil
}

// SourceBuilds are the tool modules that build their CLI from source, keyed by
// directory.
// +collection
type SourceBuilds struct {
	// Paths are the tool modules' directories, relative to the workspace.
	// +keys
	Paths []string
	// Root holds what any build's check may read.
	Root *dagger.Directory
}

// SourceBuild returns the build of the tool module at dir.
// +get
func (s *SourceBuilds) SourceBuild(ctx context.Context, dir string) (*SourceBuild, error) {
	source, err := collection.Source(ctx, s.Root, sourceBuildsFiles, dir)
	if err != nil {
		return nil, err
	}

	return &SourceBuild{Path: dir, Source: source}, nil
}

// SourceBuild is one CLI a tool module builds from source.
type SourceBuild struct {
	// Path is the tool module's directory, relative to the workspace.
	Path string
	// Source holds the module's record and its pins.
	Source *dagger.Directory
}

// Vulnerabilities fails when the CLI reaches a vulnerability a tagged release fixes.
//
// It fails too when the CLI could not be built or scanned.
//
// No prebuilt binary is pinned for such a CLI, so vuln-validate/binaries does
// not read it. This builds it as generate/installs does to choose its floors,
// with the symbol table that tells govulncheck which functions it holds, and
// scans it. A floor fixes a vulnerability in a module the build uses, and
// generate/installs finds it; one in Go's standard library is fixed by the Go
// the workspace pins.
//
// A vulnerability it reaches that no tagged release fixes does not fail it: no
// floor or pin could make it pass, and no statement can accept one for a build
// from source yet. A note on its receipt names each. vuln-validate/binaries is
// stricter, and refuses one until an OpenVEX statement accepts it.
//
// It finds a CLI by its module's tool.yaml, so it does not cover one that other
// code builds from source, as talos-validate builds the next release's talosctl.
//
// Its receipt examines the module's record, and finds each fixed vulnerability
// the CLI reaches.
// +check
// +cache="24h"
func (b *SourceBuild) Vulnerabilities(ctx context.Context) error {
	return keep(ctx, "validate source-builds", func(run *sarif.Run) error {
		binary := generate.New().SourceBinary(b.Source, b.Path)

		fixes, err := fixesOf(ctx, binary)
		if err != nil {
			return err
		}

		unfixed, err := vulnvalidate.New().Unfixed(ctx, binary)
		if err != nil {
			return err
		}

		judgeBuild(run, path.Join(b.Path, record.File), fixes, unfixed)

		return nil
	})
}

// fix is a vulnerability a binary reaches, and the module and version of it
// that fix it.
type fix struct {
	id, module, version string
}

// fixesOf returns what vuln-validate finds binary reaching that a tagged
// release fixes.
func fixesOf(ctx context.Context, binary *dagger.File) ([]fix, error) {
	found, err := vulnvalidate.New().Fixes(ctx, binary)
	if err != nil {
		return nil, err
	}

	fixes := make([]fix, len(found))
	for i := range found {
		f := &fixes[i]
		if f.id, err = found[i].Vulnerability(ctx); err != nil {
			return nil, err
		}

		if f.module, err = found[i].Module(ctx); err != nil {
			return nil, err
		}

		if f.version, err = found[i].Version(ctx); err != nil {
			return nil, err
		}
	}

	return fixes, nil
}

// judgeBuild fills run with file, the record of the build examined, a result
// for each of fixes, and a note that names unfixed, the vulnerabilities it
// reaches that nothing yet fixes, so that a pass says what it leaves out.
func judgeBuild(run *sarif.Run, file string, fixes []fix, unfixed []string) {
	found := make([]finding, len(fixes))
	for i, f := range fixes {
		found[i] = finding{file: file, message: f.message()}
	}

	// Another module builds what the record names, and says nothing of the record.
	outcome.Given(run, outcome.KindFile, file)
	judge(run, "source-build-reaches-fixed", found)

	if len(unfixed) > 0 {
		run.Invocations[0].AddToolExecutionNotification(sarif.NewNotification().WithLevel("note").
			WithDescriptor(sarif.NewReportingDescriptorReference().WithID(unfixedID)).
			WithMessage(sarif.NewTextMessage(fmt.Sprintf(
				"%d reached that no tagged release fixes, not refused: %s",
				len(unfixed), strings.Join(unfixed, ", ")))))
	}
}

// message says what f is and what to do about it.
func (f *fix) message() string {
	if f.module == stdlib {
		return fmt.Sprintf("the CLI built from source reaches %s in Go's standard library, which "+
			"Go %s fixes: move the workspace's Go pin to it; no floor can fix this",
			f.id, strings.TrimPrefix(f.version, "v"))
	}

	return fmt.Sprintf("the CLI built from source reaches %s, which %s %s fixes: "+
		"generate/installs writes the floor that builds with it", f.id, f.module, f.version)
}
