// Package main is a Dagger module that checks the workspace's kustomizations
// build, and that the KRM function images it publishes build reproducibly.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/discovery/directory"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/workspace"
	gomodule "github.com/khrisrichardson/khres/modules/golang/go/pkg/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/kustomization"
	"github.com/khrisrichardson/khres/modules/siderolabs/talos/pkg/fleet"

	"dagger/kustomize-validate/internal/dagger"
	"dagger/kustomize-validate/internal/dagger/clients/kustomize"
)

// KustomizeValidate checks the workspace's kustomizations and KRM functions.
type KustomizeValidate struct{}

// reproducibleFiles is what Reproducible reads: every KRM function's sources.
var reproducibleFiles = declaration.Files{Inputs: []string{pins.Transformers}}

// Reproducible fails when a KRM function image does not build reproducibly.
//
// Every KRM function the workspace has, a formatter as much as a pin
// transformer, is built twice: as it is ordinarily built, which may come from
// Dagger's or Go's build cache, and from scratch, sharing no cached result with
// either. The two binaries must be byte for byte the same, and the two images,
// with the same runtime, must have the same digest. So anyone with the source
// can rebuild a published image and check it is the one that was signed.
// +check
func (*KustomizeValidate) Reproducible(ctx context.Context, ws *dagger.Workspace) error {
	src, err := directory.Resolved(ctx, ws, reproducibleFiles)
	if err != nil {
		return err
	}

	found, err := kustomize.New().Functions(ctx, src)
	if err != nil {
		return err
	}
	// Each function builds from the Go module at its root, so the functions are
	// checked as their modules are, all at once.
	byRoot := map[string]*kustomize.KustomizeKrmFunction{}

	mods := make([]gomodule.GoModule, 0, len(found))
	for i := range found {
		root, err := found[i].Root(ctx)
		if err != nil {
			return err
		}

		byRoot[root] = &found[i]
		mods = append(mods, gomodule.GoModule{Path: root})
	}

	return gomodule.Each(ctx, mods, func(ctx context.Context, m gomodule.GoModule) error {
		return byRoot[m.Path].Reproducible(ctx)
	})
}

// buildFiles is what Build reads: what the workspace's kustomizations build
// from, and the KRM functions' sources, from which a kustomization's
// functions run.
var buildFiles = declaration.Files{
	Inputs: []string{pins.Transformers, kustomization.References},
}

// Build fails when a kustomization does not build, or nothing builds it.
//
// Every kustomization is built, through each one no other builds on. A Talos
// fleet, which kustomize alone does not build, is the exception: its documents
// are not Kubernetes resources, so each of its nodes is built by rendering it.
// A fleet's kustomization that no node builds on would then be built by
// nothing, so it fails here. A KRM function the workspace builds
// runs from its source, not from its published image, so a kustomization that
// runs one checks the function as it is.
// +check
func (*KustomizeValidate) Build(ctx context.Context, ws *dagger.Workspace) error {
	k := kustomize.New()

	src, err := directory.Resolved(ctx, ws, buildFiles)
	if err != nil {
		return err
	}

	roots, err := k.Kustomizations(ctx, src)
	if err != nil {
		return err
	}

	fleets, err := fleet.Find(ctx, src)
	if err != nil {
		return err
	}

	build, orphans := byBuilder(roots, fleets)

	var errs []error
	for _, dir := range orphans {
		errs = append(errs, fmt.Errorf("%s: no node of its Talos fleet builds on it, "+
			"so nothing builds it", dir))
	}

	for _, dir := range build {
		if _, err := k.BuildKustomization(ctx, src, dir); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", dir, err))
		}
	}

	return errors.Join(errs...)
}

// byBuilder splits roots, the kustomizations no other builds on, into those
// kustomize builds and those inside a Talos fleet that are not its nodes, which
// nothing builds. A fleet's nodes are rendered, not built by kustomize, and are in
// neither.
func byBuilder(roots []string, fleets []fleet.Fleet) (build, orphans []string) {
	for _, dir := range roots {
		i := slices.IndexFunc(fleets, func(f fleet.Fleet) bool { return workspace.Within(dir, f.Root) })
		switch {
		case i < 0:
			build = append(build, dir)
		case !slices.ContainsFunc(fleets[i].Nodes, func(n fleet.Node) bool {
			return dir == n.Path
		}):
			orphans = append(orphans, dir)
		}
	}

	return build, orphans
}
