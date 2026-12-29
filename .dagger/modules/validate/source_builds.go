// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"path"
	"strings"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/collection"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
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

// Vulnerabilities fails when the CLI reaches a known vulnerability.
//
// It fails too when the CLI could not be built or scanned.
//
// No prebuilt binary is pinned for such a CLI, or none for a host that runs macOS, so
// vuln-validate/binaries does not read it. This builds it as generate/installs does to
// choose its floors, with the symbol table that tells govulncheck which functions it
// holds, and scans it. A floor fixes a vulnerability in a module the build uses, and
// generate/installs finds it; one in Go's standard library is fixed by the Go
// the workspace pins.
//
// One that no tagged release fixes fails it too, as it does
// vuln-validate/binaries, though no floor or pin can clear it. Nor can a
// statement accept it yet: vuln-validate/binaries takes only those about a
// prebuilt binary. What is left is another form of the CLI, or none.
//
// It finds a CLI by its module's tool.yaml, so it does not cover one that other
// code builds from source, as talos-validate builds the next release's talosctl.
//
// Its receipt examines the module's record, and finds each vulnerability the CLI
// reaches, with what fixes it.
// +check
// +cache="24h"
//
//nolint:daggercontrol // vuln-validate/planted controls the scanner it judges by
func (b *SourceBuild) Vulnerabilities(ctx context.Context) error {
	return keep(ctx, "validate source-builds", func(run *sarif.Run) error {
		binary := generate.New().SourceBinary(b.Source, b.Path)

		scanner := vulnvalidate.New()

		fixes, err := fixesOf(ctx, scanner, binary)
		if err != nil {
			return err
		}

		unfixed, err := scanner.Unfixed(ctx, binary)
		if err != nil {
			return err
		}

		file := path.Join(b.Path, record.File)

		contents, err := (treedirectory.Tree{Directory: b.Source}).Contents(ctx, file)
		if err != nil {
			return err
		}

		r, err := record.Parse(contents)
		if err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}

		judgeBuild(run, file, builtCLI(path.Base(b.Path), &r.Install), fixes, unfixed)

		return nil
	})
}

// fix is a vulnerability a binary reaches, and the module and version of it
// that fix it.
type fix struct {
	id, module, version string
}

// fixesOf returns what scanner finds binary reaching that a tagged release
// fixes.
func fixesOf(
	ctx context.Context, scanner *vulnvalidate.VulnValidate, binary *dagger.File,
) ([]fix, error) {
	found, err := scanner.Fixes(ctx, binary)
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

// builtCLI names the build of name that i installs. One for a host Wolfi has no
// package for is named with its commit: the inventory of pins lists the package, not
// the source, so nothing else leads from a finding to what was built.
func builtCLI(name string, i *record.Install) string {
	if i.Wolfi != nil && i.Wolfi.Elsewhere != nil {
		return fmt.Sprintf("%s %s, built from source at %s for a host Wolfi has no package for,",
			name, i.Wolfi.Elsewhere.Ref, i.Wolfi.Elsewhere.Commit)
	}

	return name + ", built from source,"
}

// judgeBuild fills run with file, the record of the build examined, and a result
// for each of fixes and of unfixed, the vulnerabilities built, the CLI, reaches that a
// tagged release fixes and that none does.
func judgeBuild(run *sarif.Run, file, built string, fixes []fix, unfixed []string) {
	const rule = "source-build-reaches-vulnerability"

	found := make([]checks.Finding, 0, len(fixes)+len(unfixed))
	for i := range fixes {
		found = append(found, checks.Finding{
			URI: file, Rule: rule, Message: built + " " + fixes[i].message(),
		})
	}

	for _, id := range unfixed {
		found = append(found, checks.Finding{
			URI: file, Rule: rule, Message: fmt.Sprintf("%s reaches %s, which no "+
				"tagged release fixes, so there is no version to raise and no way "+
				"to accept it yet: install another form of the CLI, or remove it", built, id),
		})
	}

	// Another module builds what the record names, and says nothing of the record.
	outcome.Given(run, outcome.KindFile, file)
	judge(run, found)
}

// message says what f is, after the CLI that reaches it, and what to do about it.
func (f *fix) message() string {
	if f.module == stdlib {
		return fmt.Sprintf("reaches %s in Go's standard library, which "+
			"Go %s fixes: move the workspace's Go pin to it; no floor can fix this",
			f.id, strings.TrimPrefix(f.version, "v"))
	}

	return fmt.Sprintf("reaches %s, which %s %s fixes: "+
		"generate/installs writes the floor that builds with it", f.id, f.module, f.version)
}
