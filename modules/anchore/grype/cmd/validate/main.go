// Package main is a Dagger module that checks the KRM function images this
// workspace publishes for known vulnerabilities with a fix, with grype.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	"errors"
	"fmt"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/discovery/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"

	"dagger/grype-validate/internal/dagger"
	"dagger/grype-validate/internal/dagger/clients/grype"
	"dagger/grype-validate/internal/dagger/clients/kustomize"
)

// failOnExit is grype's exit code when it finds a vulnerability at the
// --fail-on severity or above.
const failOnExit = 2

// GrypeValidate checks the workspace's published images with grype.
type GrypeValidate struct{}

// imagesFiles is what Images reads: the KRM functions' sources, which their
// SBOMs are built from, and grype's database, which changes with no change here.
var imagesFiles = declaration.Files{Inputs: []string{pins.Transformers}, Network: true}

// Images fails when a published KRM function image has a vulnerability with a fix.
//
// It scans every KRM function the workspace ships, a formatter as much as a
// pin transformer. grype reads each image's SPDX SBOM, the one a signed
// publish attaches, and reports only vulnerabilities that have a fixed
// version: an unfixed one is no update away from gone. Any severity fails,
// since a fix exists. grype's database is cached between runs and refreshed
// when it is out of date.
// +check
func (*GrypeValidate) Images(ctx context.Context, ws *dagger.Workspace) error {
	src, err := directory.Resolved(ctx, ws, imagesFiles)
	if err != nil {
		return err
	}

	found, err := kustomize.New().Functions(ctx, src)
	if err != nil {
		return err
	}

	scanner := grype.New().Ctr().
		WithMountedCache("/root/.cache/grype", core.NewCacheVolume("grype-db"))

	var errs []error

	for _, f := range found {
		name, err := f.Name(ctx)
		if err != nil {
			return err
		}

		_, err = scanner.
			WithMountedFile("/sbom.spdx.json", f.Sbom()).
			WithExec([]string{
				"sbom:/sbom.spdx.json", "--only-fixed", "--fail-on", "negligible",
				"--output", "table",
			}, dagger.ContainerWithExecOpts{UseEntrypoint: true}).
			Sync(ctx)
		// grype exits 2 when it finds a vulnerability at the --fail-on
		// severity or above, and 1 when it cannot scan.
		if exec, ok := errors.AsType[*core.ExecError](err); ok && exec.ExitCode == failOnExit {
			errs = append(errs, fmt.Errorf("%s has vulnerabilities with fixes:\n%s", name, exec.Stdout))

			continue
		}

		if err != nil {
			return fmt.Errorf("%s: run grype: %w", name, declaration.Explain(err))
		}
	}

	return errors.Join(errs...)
}
