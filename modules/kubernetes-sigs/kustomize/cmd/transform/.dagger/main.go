// Package main is a Dagger module for the kustomize transformer, a KRM function
// that formats Kubernetes and kustomization manifests, and its generators.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	"fmt"
	"path"
	"slices"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	krmfunction "github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm/function"

	"dagger/kustomize-transform/internal/dagger"
	"dagger/kustomize-transform/internal/dagger/clients/kustomize"
)

// KustomizeTransform builds the kustomize transformer KRM function and runs it over manifests.
type KustomizeTransform struct{}

// manifests are the files the transformer formats.
var manifests = []string{"**/kustomization.yaml", "**/resources.yaml"}

// formatFiles is what Format reads, the manifests and the transformer's source,
// and lays out: the manifests.
var formatFiles = declaration.Files{
	Inputs: slices.Concat(manifests, []string{pins.Transformers}),
	Outputs: []declaration.Output{{
		Kind: declaration.Shared, Paths: manifests, Part: declaration.Layout(),
	}},
}

// Format lays out kustomization.yaml and resources.yaml files as kustomize does.
//
// The patches inside PatchTransformers included. Its stale check fails when one
// of them is not formatted.
// +generate
func (*KustomizeTransform) Format(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, formatFiles, &cs, &err)

	src, err := directory.Resolved(ctx, ws, formatFiles)
	if err != nil {
		return nil, err
	}

	return changes(ctx,
		src.Filter(dagger.DirectoryFilterOpts{Exclude: krmfunction.BuildExcludes}), src)
}

// Changes runs the transformer over source's kustomization.yaml and
// resources.yaml files and returns what it changed, for review before it is
// applied.
func (*KustomizeTransform) Changes(
	ctx context.Context,
	// The workspace; the transformer builds its own binary from its sources there.
	ws *dagger.Workspace,
	// The manifests to format; the workspace when omitted.
	// +optional
	source *dagger.Directory,
) (*dagger.Changeset, error) {
	repo := declaration.Sources(ws)
	if source == nil {
		source = repo
	}

	return changes(ctx,
		repo.Filter(dagger.DirectoryFilterOpts{Exclude: krmfunction.BuildExcludes}), source)
}

// changes runs the transformer, built from repo, over source's manifests and
// returns what it changed. kustomize fn run writes back every file it reads,
// with its own indentation, so the function sees only the files it formats.
func changes(ctx context.Context, repo, source *dagger.Directory) (*dagger.Changeset, error) {
	owned := source.Filter(dagger.DirectoryFilterOpts{Include: manifests})

	f, err := ownFunction(ctx, repo)
	if err != nil {
		return nil, err
	}

	formatted := f.Exec(kustomize.New().Ctr(), owned)

	return source.WithChanges(formatted).Changes(source).Sync(ctx)
}

// ownFunction returns the KRM function this module runs, among those the
// kustomize module finds in repo: the one whose main package holds this Dagger
// module.
func ownFunction(
	ctx context.Context, repo *dagger.Directory,
) (*kustomize.KustomizeKrmFunction, error) {
	dir, err := declaration.DaggerModuleDir(ctx)
	if err != nil {
		return nil, err
	}

	functions, err := kustomize.New().Functions(ctx, repo)
	if err != nil {
		return nil, fmt.Errorf("find the KRM functions: %w", err)
	}

	mains := make([]string, len(functions))

	for i := range functions {
		if mains[i], err = functions[i].Main(ctx); err != nil {
			return nil, err
		}
	}

	i, err := holding(mains, dir)
	if err != nil {
		return nil, err
	}

	return &functions[i], nil
}

// holding returns the index of the main package among mains that holds the
// Dagger module in dir: its parent.
func holding(mains []string, dir string) (int, error) {
	if i := slices.Index(mains, path.Dir(dir)); i >= 0 {
		return i, nil
	}

	return 0, fmt.Errorf("no KRM function's main package holds the Dagger module in %s", dir)
}
