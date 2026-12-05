// Package main is a Dagger module that checks the workspace's kustomizations
// build, and that the KRM function images it publishes build reproducibly.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"

	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/workspace"
	"github.com/khrisrichardson/khres/toolchains/siderolabs/talos/pkg/fleet"

	"dagger/kustomize-validate/internal/dagger"
	"dagger/kustomize-validate/internal/dagger/clients/kustomize"
)

// KustomizeValidate checks the workspace's kustomizations and KRM functions.
type KustomizeValidate struct{}

// Reproducible fails when a KRM function image does not build reproducibly.
//
// Each function is built twice from scratch, sharing no cached result with
// Dagger or with Go's build cache, and the two binaries must be byte for byte
// the same, and the two images, with the same runtime, must have the same
// digest. So anyone with the source can rebuild a published image and check it
// is the one that was signed.
// +check
func (*KustomizeValidate) Reproducible(ctx context.Context, ws *dagger.Workspace) error {
	functions, err := kustomize.New().Functions(ctx, ws)
	if err != nil {
		return err
	}
	// Each function builds from the Go module at its root, so the functions are
	// checked as their modules are, all at once.
	byRoot := map[string]*kustomize.KustomizeKrmFunction{}
	mods := make([]workspace.GoModule, 0, len(functions))
	for i := range functions {
		root, err := functions[i].Root(ctx)
		if err != nil {
			return err
		}
		byRoot[root] = &functions[i]
		mods = append(mods, workspace.GoModule{Path: root})
	}
	return workspace.Each(ctx, mods, func(ctx context.Context, m workspace.GoModule) error {
		return byRoot[m.Path].Reproducible(ctx)
	})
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
	roots, err := k.Kustomizations(ctx, ws)
	if err != nil {
		return err
	}
	fleets, err := fleet.Find(ctx, workspace.Sources(ws))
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
		if _, err := k.BuildKustomization(ctx, ws, dir); err != nil {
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
			return dir == path.Join(fleets[i].Root, n.Dir())
		}):
			orphans = append(orphans, dir)
		}
	}
	return build, orphans
}
