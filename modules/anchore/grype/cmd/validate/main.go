// Package main is a Dagger module that checks the KRM function images this
// workspace publishes for known vulnerabilities with a fix, with grype.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"

	"dagger/grype-validate/internal/dagger"
	"dagger/grype-validate/internal/dagger/clients/grype"
	"dagger/grype-validate/internal/dagger/clients/kustomize"
)

// GrypeValidate checks the workspace's published images with grype.
type GrypeValidate struct{}

// imagesFiles is what Images reads: the KRM functions' sources, which their
// SBOMs are built from, and grype's database, which changes with no change here.
var imagesFiles = declaration.Files{Inputs: []string{pins.Transformers}, Network: true}

// Images fails when a published KRM function image has a vulnerability with a fix.
//
// It fails too when grype could not tell.
//
// It scans every KRM function the workspace ships, a formatter as much as a
// pin transformer. grype reads each image's SPDX SBOM, the one a signed
// publish attaches, and reports only vulnerabilities that have a fixed
// version: an unfixed one is no update away from gone. Any severity fails,
// since a fix exists. Its receipt is grype's own SARIF: what it found is each
// result grype gives, naming the image it was found in, and what it examined
// is each image, named by the main package it is built from. Without
// --fail-on grype exits 0 whatever it finds, so any other status, or a report
// that does not read, could not run, never a pass. grype's database is cached
// between runs and refreshed when it is out of date.
// +check
func (*GrypeValidate) Images(ctx context.Context, ws *dagger.Workspace) error {
	g := grype.New()

	version, err := g.Pinned(ctx)
	run := outcome.NewRun("grype", version)

	var src *core.Directory
	if err == nil {
		src, err = directory.Resolved(ctx, ws, imagesFiles)
	}

	if err == nil {
		err = images(ctx, g, src, run)
	}

	if err != nil {
		// A guard's error path is never a pass: what failed is why it could
		// not run, and the receipt says so.
		outcome.Failed(run, declaration.Explain(err))
	}

	outcome.Record(ctx, run)

	return outcome.Err(run)
}

// images scans the images of src's KRM functions with g and fills run, and
// returns why it could not run, if it could not.
func images(ctx context.Context, g *grype.Grype, src *core.Directory, run *sarif.Run) error {
	found, err := kustomize.New().Functions(ctx, src)
	if err != nil {
		return err
	}

	scanner := g.Ctr().
		WithMountedCache("/root/.cache/grype", core.NewCacheVolume("grype-db"))

	scans, err := scanImages(ctx, scanner, found)
	if err != nil {
		return err
	}

	return judge(run, scans)
}
