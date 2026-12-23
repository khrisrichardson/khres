// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"dagger.io/dagger/core"

	"dagger/grype-validate/internal/dagger/clients/kustomize"
)

// sbomPath is where an image's SPDX SBOM is mounted for grype to read.
const sbomPath = "/sbom.spdx.json"

// errNoFunction is why a check could not run for a module that holds no KRM
// function.
var errNoFunction = errors.New("holds no KRM function")

// imageScan is one grype run over a KRM function image's SBOM.
type imageScan struct {
	// image is the repository path of the function's main package, which
	// its image is built from.
	image string
	// code is grype's exit status.
	code int
	// report is grype's SARIF, when it exited 0.
	report string
	// stderr is what grype printed when it did not exit 0.
	stderr string
}

// functionIn returns the KRM function of src whose Go module is in module. src
// holds the modules that one is built with too, which may hold functions of
// their own.
func functionIn(
	ctx context.Context, src *core.Directory, module string,
) (*kustomize.KustomizeKrmFunction, error) {
	found, err := kustomize.New().Functions(ctx, src)
	if err != nil {
		return nil, err
	}

	for i := range found {
		root, err := found[i].Root(ctx)
		if err != nil {
			return nil, err
		}

		if root == module {
			return &found[i], nil
		}
	}

	return nil, fmt.Errorf("%s: %w", module, errNoFunction)
}

// scanImage runs grype over the SBOM of f's image and returns the run, or why
// it could not be started or read.
func scanImage(
	ctx context.Context, scanner *core.Container, f *kustomize.KustomizeKrmFunction,
) (imageScan, error) {
	image, err := f.Main(ctx)
	if err != nil {
		return imageScan{}, err
	}

	scan := imageScan{image: image}

	// Any status but 0 is an error here, since Dagger caches a run it
	// accepts: a run the network cut short would be replayed to a retry.
	scan.report, err = scanner.
		WithMountedFile(sbomPath, f.Sbom()).
		WithExec([]string{"sbom:" + sbomPath, "--only-fixed", "--output", "sarif"},
			core.ContainerWithExecOpts{UseEntrypoint: true}).
		Stdout(ctx)

	if exited, ok := errors.AsType[*core.ExecError](err); ok {
		scan.code, scan.stderr = exited.ExitCode, exited.Stderr
	} else if err != nil {
		return imageScan{}, fmt.Errorf("%s: run grype: %w", image, err)
	}

	return scan, nil
}

// judge fills run from scan, grype's run over the image, and returns why it
// could not run, if it could not. Without --fail-on grype exits 0 whatever it
// finds, so any other status could not run, as does a report that does not
// read as one SARIF run. What it examined is the image, named by the main
// package it is built from; what it found is every result grype gives, as
// grype states it, with SARIF's analysisTarget naming the image, since grype's
// own locations are paths inside it.
func judge(run *sarif.Run, scan imageScan) error {
	run.Results = []*sarif.Result{}
	run.AddDistinctArtifact(scan.image)
	invocation := run.Invocations[0].WithExitCode(scan.code)

	if scan.code != 0 {
		return fmt.Errorf("%s: grype exited %d: %s", scan.image, scan.code, scan.stderr)
	}

	read, err := sarif.FromString(scan.report)
	if err != nil {
		return fmt.Errorf("%s: read grype's SARIF: %w", scan.image, err)
	}

	if len(read.Runs) != 1 {
		return fmt.Errorf("%s: grype's SARIF holds %d runs, not one", scan.image,
			len(read.Runs))
	}

	for _, r := range read.Runs[0].Results {
		run.Results = append(run.Results,
			r.WithAnalysisTarget(sarif.NewSimpleArtifactLocation(scan.image)))
	}

	invocation.WithExecutionSuccessful(true)

	return nil
}
