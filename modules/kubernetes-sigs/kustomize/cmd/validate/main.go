// Package main is a Dagger module that checks the workspace's kustomizations
// build, and that the KRM function images the repository publishes build
// reproducibly.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/collection"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/kustomization"

	"dagger/kustomize-validate/internal/dagger"
)

// KustomizeValidate checks the workspace's kustomizations and KRM functions.
type KustomizeValidate struct {
	// BuiltElsewhere are the directories whose kustomizations another tool
	// builds.
	BuiltElsewhere []string
}

// New returns the checks, leaving out the kustomizations another tool builds.
func New(
	// The directories whose kustomizations a tool other than kustomize builds,
	// relative to the workspace. A generator of that tool's module writes them
	// into dagger.toml, as talos-transform/built-elsewhere writes each Talos
	// fleet's.
	// +optional
	builtElsewhere []string,
) *KustomizeValidate {
	return &KustomizeValidate{BuiltElsewhere: builtElsewhere}
}

// functionsFiles is what the check of each KRM function reads: what its image
// is built from.
var functionsFiles = declaration.Files{Collection: pins.Transformers}

// Functions returns the workspace's KRM functions, each image checked by a
// check of its own that holds only what that function is built from.
//
// They are every KRM function the workspace has, a formatter as much as a pin
// transformer.
func (*KustomizeValidate) Functions(
	ctx context.Context, ws *dagger.Workspace,
) (*KrmFunctions, error) {
	modules, root, err := collection.Root(ctx, ws, functionsFiles)
	if err != nil {
		return nil, err
	}

	return &KrmFunctions{Modules: modules, Root: root}, nil
}

// KrmFunctions are the workspace's KRM functions, keyed by the directory of
// their Go module.
// +collection
type KrmFunctions struct {
	// Modules are the directories of the functions' Go modules, relative to
	// the workspace.
	// +keys
	Modules []string
	// Root holds what any function's check may read.
	Root *dagger.Directory
}

// KrmFunction returns the KRM function whose Go module is in path.
// +get
func (f *KrmFunctions) KrmFunction(ctx context.Context, path string) (*KrmFunction, error) {
	source, err := collection.Source(ctx, f.Root, functionsFiles, path)
	if err != nil {
		return nil, err
	}

	return &KrmFunction{Module: path, Source: source}, nil
}

// KrmFunction is one KRM function. (Not "Function": that name is taken by the
// Dagger core API.)
type KrmFunction struct {
	// Module is the directory of the function's Go module, relative to the
	// workspace.
	Module string
	// Source holds what the function is built from.
	Source *dagger.Directory
}

// Reproducible fails when the function's image does not build reproducibly.
//
// It fails too when a build fails, which leaves nothing to compare.
//
// The function is built twice: as it is ordinarily built, which may come from
// Dagger's or Go's build cache, and from scratch, sharing no cached result with
// either. The two binaries must be byte for byte the same, and the two images,
// with the same runtime, must have the same digest. So anyone with the source
// can rebuild a published image and check it is the one that was signed. Its
// receipt examines the function's module and finds its binary or its image
// when the two builds of it differ.
// +check
func (f *KrmFunction) Reproducible(ctx context.Context) error {
	return checkReceipt(ctx, reproducible, f.Source, nil,
		func(ctx context.Context, src *core.Directory, run *sarif.Run) error {
			return reproducibility(ctx, src, f.Module, run)
		})
}

// rootsFiles is what the check of each root kustomization reads: what its
// build reaches, and the KRM functions' sources, from which a kustomization's
// functions run: a workspace may hold none.
var rootsFiles = declaration.Files{
	Collection: kustomization.Roots,
	Inputs:     []string{pins.FunctionSources},
}

// Roots returns the workspace's root kustomizations, those no other builds on,
// each built by a check of its own that holds only what its build reaches.
//
// A root at or under a directory of the builtElsewhere setting is another
// tool's to build, and none of them; each root's check prints which roots the
// setting leaves out, and under which directory. A Talos fleet's are such: its
// documents are not Kubernetes resources, so each of its nodes is rendered,
// and talos-validate's fleets check finds a fleet's kustomization that no node
// builds on.
func (k *KustomizeValidate) Roots(ctx context.Context, ws *dagger.Workspace) (*Roots, error) {
	paths, root, err := collection.Root(ctx, ws, rootsFiles)
	if err != nil {
		return nil, err
	}

	kept, left, err := ownRoots(ctx, treedirectory.Tree{Directory: root}, paths, k.BuiltElsewhere)
	if err != nil {
		return nil, err
	}

	return &Roots{Paths: kept, Root: root, LeftOut: left}, nil
}

// ownRoots returns those of paths, the keys of the roots found in root, that
// kustomize builds, and what says, for each of elsewhere, which roots it leaves
// out. dagger.toml may have left them out of paths already, so they are read from
// root. With no root to build it returns the key collection.Nothing, and then says
// why elsewhere is wrong when it is, for that key's check to report: an error here
// would stop the checks of every other collection.
func ownRoots(
	ctx context.Context, root tree.Tree, paths, elsewhere []string,
) (kept, leftOut []string, err error) {
	left, err := kustomization.LeaveOut(ctx, root, elsewhere)
	if err != nil {
		if slices.Contains(paths, collection.Nothing) {
			return paths, []string{err.Error()}, nil
		}

		return nil, nil, err
	}

	for _, l := range left {
		leftOut = append(leftOut, l.String())
	}

	kept = kustomization.Kept(paths, left)
	if len(kept) == 0 {
		kept = []string{collection.Nothing}
	}

	return kept, leftOut, nil
}

// Roots are the workspace's root kustomizations, keyed by directory.
// +collection
type Roots struct {
	// Paths are the roots' directories, relative to the workspace.
	// +keys
	Paths []string
	// Root holds what any root's check may read.
	Root *dagger.Directory
	// LeftOut says, for each directory of the builtElsewhere setting, which
	// roots it leaves out.
	LeftOut []string
}

// Kustomization returns the root kustomization in path.
// +get
func (r *Roots) Kustomization(ctx context.Context, path string) (*Kustomization, error) {
	source, err := collection.Source(ctx, r.Root, rootsFiles, path)
	if path == collection.Nothing && len(r.LeftOut) > 0 {
		return nil, fmt.Errorf("%s: %w", strings.Join(r.LeftOut, "; "), err)
	}

	if err != nil {
		return nil, err
	}

	return &Kustomization{Path: path, Source: source, LeftOut: r.LeftOut}, nil
}

// Kustomization is one root kustomization.
type Kustomization struct {
	// Path is the root's directory, relative to the workspace.
	Path string
	// Source holds what the root's build reaches, and the KRM functions'
	// sources.
	Source *dagger.Directory
	// LeftOut says, for each directory of the builtElsewhere setting, which
	// roots it leaves out, so a check of any root names those with none.
	LeftOut []string
}

// Build fails when the kustomization fails to build or its own patch does nothing.
//
// It fails too when its build cannot be run, which tells nothing of the
// kustomization.
//
// A KRM function the workspace builds runs from its source, not from its
// published image, so a kustomization that runs one checks the function as it
// is.
//
// A patch whose target selects nothing builds without an error, so it can
// change nothing and say nothing. Each patch of the root's own kustomization
// file that names a target is built without as well: one that changes nothing
// fails, whether its target selects no resource or what it sets is already
// so. No other build reaches the root's own file, so its patches are judged
// here; a base's are base-patches', since a base's patch need change only one
// of the builds that reach it, which this check, holding only its own root's,
// cannot see.
//
// Its receipt examines the kustomization, and finds it when kustomize rejects
// it, with what kustomize said, and each patch of its own that changes
// nothing.
// +check
func (k *Kustomization) Build(ctx context.Context) error {
	printLines(k.LeftOut)

	return checkReceipt(ctx, build, k.Source, nil,
		func(ctx context.Context, src *core.Directory, run *sarif.Run) error {
			return rootBuild(ctx, src, k.Path, run)
		})
}

// basePatchesFiles is what BasePatches reads: what every root kustomization's
// build reaches, and the KRM functions' sources.
var basePatchesFiles = declaration.Files{
	Inputs: []string{pins.FunctionSources, kustomization.Roots},
}

// BasePatches fails when a base's patch changes no build that reaches it.
//
// A base is a kustomization another builds on. It fails too when a build
// cannot be run, which tells nothing of the kustomizations.
//
// Each root kustomization is built, and built again without each patch that
// names a target in each base its build reaches. A base's patch fails only
// when no root build that reaches it changes without it, whether its target
// selects no resource or what it sets is already so: a base shared by several
// roots may hold a patch for a resource only some of them have. So bases are
// judged here, across every root, not by each root's Build. A root kustomize
// rejects judges no patch, so with one the check could not run, naming the
// root and what kustomize said.
//
// Its receipt examines each root kustomization that builds, and finds each
// base's patch that changes nothing in any of them and that no rejected root
// reaches.
// +check
func (k *KustomizeValidate) BasePatches(ctx context.Context, ws *dagger.Workspace) error {
	src, err := directory.Resolved(ctx, ws, basePatchesFiles)

	return checkReceipt(ctx, basePatches, src, err,
		func(ctx context.Context, src *core.Directory, run *sarif.Run) error {
			return baseBuilds(ctx, src, k.BuiltElsewhere, run)
		})
}

// printLines prints each of lines to standard output, where the receipt's line
// goes.
func printLines(lines []string) {
	for _, l := range lines {
		// A line that cannot be written changes nothing about how a check ends.
		_, _ = fmt.Fprintln(os.Stdout, l)
	}
}

// checkReceipt returns the error of a check that keeps a receipt, the run of
// this module's own code named name: err, from resolving src, the files the
// check reads, or fill's, filling the run from src, is why it could not run.
func checkReceipt(
	ctx context.Context, name string, src *core.Directory, err error,
	fill func(context.Context, *core.Directory, *sarif.Run) error,
) error {
	version, versionErr := module.Version(ctx)
	run := outcome.NewRun(name, version)

	if err == nil {
		err = versionErr
	}

	if err == nil {
		err = fill(ctx, src, run)
	}

	if err != nil {
		// A guard's error path is never a pass: what failed is why it could
		// not run, and the receipt says so.
		outcome.Failed(run, declaration.Explain(err))
	}

	outcome.Record(ctx, run)

	return outcome.Err(run)
}
