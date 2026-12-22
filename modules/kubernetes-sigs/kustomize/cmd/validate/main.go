// Package main is a Dagger module that checks the workspace's kustomizations
// build, and that the KRM function images it publishes build reproducibly.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	"path/filepath"
	"slices"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/module"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/discovery/directory"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/kustomization"
	"github.com/khrisrichardson/khres/modules/siderolabs/talos/pkg/fleet"

	"dagger/kustomize-validate/internal/dagger"
)

// KustomizeValidate checks the workspace's kustomizations and KRM functions.
type KustomizeValidate struct{}

// reproducibleFiles is what Reproducible reads: every KRM function's sources.
var reproducibleFiles = declaration.Files{Inputs: []string{pins.Transformers}}

// Reproducible fails when a KRM function image does not build reproducibly.
//
// It fails too when a build fails, which leaves nothing to compare.
//
// Every KRM function the workspace has, a formatter as much as a pin
// transformer, is built twice: as it is ordinarily built, which may come from
// Dagger's or Go's build cache, and from scratch, sharing no cached result with
// either. The two binaries must be byte for byte the same, and the two images,
// with the same runtime, must have the same digest. So anyone with the source
// can rebuild a published image and check it is the one that was signed. Its
// receipt examines each function's module and finds each binary or image
// whose two builds differ.
// +check
func (*KustomizeValidate) Reproducible(ctx context.Context, ws *dagger.Workspace) error {
	src, err := directory.Resolved(ctx, ws, reproducibleFiles)

	return checkReceipt(ctx, reproducible, src, err, reproducibility)
}

// buildFiles is what Build reads: what the workspace's kustomizations build
// from, and the KRM functions' sources, from which a kustomization's
// functions run.
var buildFiles = declaration.Files{
	Inputs: []string{pins.Transformers, kustomization.References},
}

// Build fails when a kustomization fails to build, or a patch changes nothing.
//
// It fails too when a build cannot be run, which tells nothing of the
// kustomization.
//
// Every kustomization is built, through each one no other builds on. A Talos
// fleet, which kustomize alone does not build, is the exception: its documents
// are not Kubernetes resources, so each of its nodes is built by rendering it,
// and talos-validate's fleets check finds a fleet's kustomization that no node
// builds on. A KRM function the workspace builds runs from its source, not
// from its published image, so a kustomization that runs one checks the
// function as it is.
//
// A patch whose target selects nothing builds without an error, so it can
// change nothing and say nothing. Each patch that names a target, in any
// kustomization a build reaches, is built without as well: one that changes no
// build reaching it fails, whether its target selects no resource or what it
// sets is already so.
//
// Its receipt examines each kustomization it builds, and finds each that
// kustomize rejects, with what kustomize said, and each patch that changes
// nothing.
// +check
func (*KustomizeValidate) Build(ctx context.Context, ws *dagger.Workspace) error {
	src, err := directory.Resolved(ctx, ws, buildFiles)

	return checkReceipt(ctx, build, src, err, kustomizationBuilds)
}

// outsideFleets returns the roots, the kustomizations no other builds on,
// that lie inside no Talos fleet: those kustomize builds. A fleet's nodes are
// rendered, not built by kustomize, and its other roots are built by nothing.
func outsideFleets(roots []string, fleets []fleet.Fleet) []string {
	return slices.DeleteFunc(slices.Clone(roots), func(dir string) bool {
		return slices.ContainsFunc(fleets, func(f fleet.Fleet) bool {
			rel, err := filepath.Rel(f.Root, dir)

			return err == nil && filepath.IsLocal(rel)
		})
	})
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
