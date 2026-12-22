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

// scanImages runs grype over each function's image SBOM and returns each
// run, or why one could not be started or read.
func scanImages(
	ctx context.Context, scanner *core.Container, found []kustomize.KustomizeKrmFunction,
) ([]imageScan, error) {
	scans := make([]imageScan, 0, len(found))

	for i := range found {
		image, err := found[i].Main(ctx)
		if err != nil {
			return nil, err
		}

		scan := imageScan{image: image}

		// Any status but 0 is an error here, since Dagger caches a run it
		// accepts: a run the network cut short would be replayed to a retry.
		scan.report, err = scanner.
			WithMountedFile(sbomPath, found[i].Sbom()).
			WithExec([]string{"sbom:" + sbomPath, "--only-fixed", "--output", "sarif"},
				core.ContainerWithExecOpts{UseEntrypoint: true}).
			Stdout(ctx)

		if exited, ok := errors.AsType[*core.ExecError](err); ok {
			scan.code, scan.stderr = exited.ExitCode, exited.Stderr
		} else if err != nil {
			return nil, fmt.Errorf("%s: run grype: %w", image, err)
		}

		scans = append(scans, scan)
	}

	return scans, nil
}

// judge fills run from scans, one grype run per image, and returns why it
// could not run, if it could not. Without --fail-on grype exits 0 whatever it
// finds, so any other status could not run, as does a report that does not
// read as one SARIF run. What it examined is each image, named by the main
// package it is built from; what it found is every result grype gives, as
// grype states it, with SARIF's analysisTarget naming the image it was found
// in, since grype's own locations are paths inside the image.
func judge(run *sarif.Run, scans []imageScan) error {
	invocation := run.Invocations[0].WithExitCode(0)
	run.Results = []*sarif.Result{}

	for _, scan := range scans {
		run.AddDistinctArtifact(scan.image)

		if scan.code != 0 {
			invocation.WithExitCode(scan.code)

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
	}

	invocation.WithExecutionSuccessful(true)

	return nil
}
