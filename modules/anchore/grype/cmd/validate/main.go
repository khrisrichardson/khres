// Package main is a Dagger module that checks the KRM function images this
// repository publishes for known vulnerabilities with a fix, with grype.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	"time"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/collection"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"

	"dagger/grype-validate/internal/dagger"
	"dagger/grype-validate/internal/dagger/clients/grype"
)

// GrypeValidate checks the repository's published images with grype.
type GrypeValidate struct {
	// Database is where the vulnerability database the caller pins is, if any.
	Database string
}

// New returns the checks, scanning with database when one is given.
func New(
	// Where the archive of the vulnerability database to scan with is, with its
	// digest, as grype names one:
	// https://grype.anchore.io/databases/v6/<archive>?checksum=sha256:<digest>.
	// A scan's verdict then follows what the caller pins. Without one grype
	// scans with the newest, and the verdict follows the day too.
	// +optional
	database string,
) *GrypeValidate {
	return &GrypeValidate{Database: database}
}

// imagesFiles is what the check of each image reads: the sources of the KRM
// function it is of, which its SBOM is built from, and grype's database, which
// changes with no change here unless the caller pins one.
var imagesFiles = declaration.Files{Collection: pins.Transformers, Network: true}

// Images returns the images of the workspace's KRM functions, each scanned by a
// check of its own that holds only what its function is built from.
//
// They are those of every KRM function the workspace ships, a formatter as much
// as a pin transformer.
func (v *GrypeValidate) Images(ctx context.Context, ws *dagger.Workspace) (*Images, error) {
	functions, root, err := collection.Root(ctx, ws, imagesFiles)
	if err != nil {
		return nil, err
	}

	return &Images{Functions: functions, Root: root, Database: v.Database}, nil
}

// Images are the images of the workspace's KRM functions, keyed by the
// directory of their function's Go module.
// +collection
type Images struct {
	// Functions are the directories of the functions' Go modules, relative to
	// the workspace.
	// +keys
	Functions []string
	// Root holds what any image's check may read.
	Root *dagger.Directory
	// Database is where the vulnerability database the caller pins is, if any.
	Database string
}

// Image returns the image of the KRM function whose Go module is in function.
// +get
func (i *Images) Image(ctx context.Context, function string) (*Image, error) {
	source, err := collection.Source(ctx, i.Root, imagesFiles, function)
	if err != nil {
		return nil, err
	}

	return &Image{Function: function, Source: source, Database: i.Database}, nil
}

// Image is the image of one KRM function.
type Image struct {
	// Function is the directory of the function's Go module, relative to the
	// workspace.
	Function string
	// Source holds what the function is built from.
	Source *dagger.Directory
	// Database is where the vulnerability database the caller pins is, if any.
	Database string
}

// Vulnerabilities fails when the image has a vulnerability with a fix.
//
// It fails too when grype could not tell. It leaves out one the function's binary
// never reaches, as govulncheck states of it.
//
// grype reads the image's SPDX SBOM, the one a signed publish attaches, and
// reports only vulnerabilities that have a fixed version: an unfixed one is no
// update away from gone. Any severity fails, since a fix exists. grype knows
// only which versions the image holds, so it is given govulncheck's OpenVEX
// statements about the function's binary, of the modules that binary alone put
// in the image. A vulnerability with no statement stays a finding.
//
// Its receipt is grype's own SARIF: what it found is each result grype gives,
// naming the image it was found in, and what it examined is the image, named by
// the main package it is built from. A note names each vulnerability a statement
// left out. Without --fail-on grype exits 0 whatever it finds, so any other
// status, or a report that does not read, could not run, never a pass.
//
// Without a database given, grype's is cached between runs and refreshed when it
// is out of date, and a run that cannot tell whether it is could not run. The
// receipt's tool names the database: when it was built and where it is from.
// govulncheck reads Go's newest database, whichever one grype is given.
// +check
// +cache="24h"
func (i *Image) Vulnerabilities(ctx context.Context) error {
	g := grype.New()

	version, err := g.Pinned(ctx)
	run := outcome.NewRun("grype", version)

	if err == nil {
		err = i.scan(ctx, g, run)
	}

	if err != nil {
		// A guard's error path is never a pass: what failed is why it could
		// not run, and the receipt says so.
		outcome.Failed(run, declaration.Explain(err))
	}

	outcome.Record(ctx, run)

	return outcome.Err(run)
}

// scan scans the image with g and fills run, and returns why it could not run,
// if it could not.
func (i *Image) scan(ctx context.Context, g *grype.Grype, run *sarif.Run) error {
	f, err := functionIn(ctx, i.Source, i.Function)
	if err != nil {
		return err
	}

	scanner, digest, err := withDatabase(g.Ctr(), i.Database, time.Now())
	if err != nil {
		return err
	}

	scanned, err := scanImage(ctx, scanner, f)
	if err != nil {
		return err
	}

	scanned.digest = digest

	return judge(run, &scanned)
}
