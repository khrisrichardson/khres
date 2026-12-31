// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/golang/vuln/pkg/vex"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"

	"dagger/grype-validate/internal/dagger/clients/kustomize"
)

// sbomPath is where an image's SPDX SBOM is mounted for grype to read.
const sbomPath = "/sbom.spdx.json"

// documentPath is where grype writes its own JSON, which names the database it
// scanned with, as its SARIF does not.
const documentPath = "/grype.json"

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
	// document is grype's own JSON of the same run, when it exited 0.
	document string
	// digest is the digest of the database archive the caller gave, if any.
	digest string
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

// scanImage runs grype over the SBOM of f's image, with the statements about its
// packages, and returns the run, or why it could not be started or read.
func scanImage(
	ctx context.Context, scanner *core.Container, f *kustomize.KustomizeKrmFunction,
) (imageScan, error) {
	image, err := f.Main(ctx)
	if err != nil {
		return imageScan{}, err
	}

	scan := imageScan{image: image}
	sbom := f.Sbom()

	listed, err := sbom.Contents(ctx)
	if err != nil {
		return imageScan{}, fmt.Errorf("%s: read its SBOM: %w", image, err)
	}

	stated, err := statements(ctx, f, listed, time.Now())
	if err != nil {
		return imageScan{}, fmt.Errorf("%s: state what it does not reach: %w", image, err)
	}

	if err = scan.run(ctx, scanner, sbom, stated); err != nil || scan.code != 0 {
		return scan, err
	}

	// grype looks for a statement by the ID it reports alone, and says itself which others
	// that one is related to. When a statement names all of those but not grype's own, a
	// second scan is given it with that one too.
	aliases, err := aliasesIn(scan.document)
	if err != nil {
		return imageScan{}, fmt.Errorf("%s: %w", image, err)
	}

	aliased, added, err := vex.WithAliases([]byte(stated), aliases)
	if err != nil {
		return imageScan{}, fmt.Errorf("%s: %w", image, err)
	}

	if added {
		err = scan.run(ctx, scanner, sbom, string(aliased))
	}

	return scan, err
}

// run fills s from a run of grype over sbom with stated, the statements about its
// packages, or returns why it could not be started or read.
func (s *imageScan) run(
	ctx context.Context, scanner *core.Container, sbom *core.File, stated string,
) error {
	// Any status but 0 is an error here, since Dagger caches a run it
	// accepts: a run the network cut short would be replayed to a retry.
	scanned := scanner.
		WithMountedFile(sbomPath, sbom).
		WithNewFile(statementsPath, stated).
		WithExec([]string{
			"sbom:" + sbomPath, "--only-fixed", "--vex", statementsPath,
			"--output", "sarif", "--output", "json=" + documentPath,
		}, core.ContainerWithExecOpts{UseEntrypoint: true})

	var err error

	s.report, err = scanned.Stdout(ctx)
	if err == nil {
		s.document, err = scanned.File(documentPath).Contents(ctx)
	}

	if exited, ok := errors.AsType[*core.ExecError](err); ok {
		s.code, s.stderr = exited.ExitCode, exited.Stderr
	} else if err != nil {
		return fmt.Errorf("%s: run grype: %w", s.image, err)
	}

	return nil
}

// judge fills run from scan, grype's run over the image, and returns why it
// could not run, if it could not. Without --fail-on grype exits 0 whatever it
// finds, so any other status could not run, as does a report that
// outcome.Results does not read, or one that names no database. What it
// examined is the image, named by the main package it is built from; what it
// found is every result grype gives, as grype states it, with SARIF's
// analysisTarget naming the image, since grype's own locations are paths inside
// it. What a statement kept from being one it notes.
func judge(run *sarif.Run, scan *imageScan) error {
	outcome.Given(run, outcome.KindContainerImage, scan.image)
	invocation := run.Invocations[0].WithExitCode(scan.code)

	if scan.code != 0 {
		return fmt.Errorf("%s: grype exited %d: %s", scan.image, scan.code, scan.stderr)
	}

	results, err := outcome.Results(scan.report)
	if err != nil {
		return fmt.Errorf("%s: grype: %w", scan.image, err)
	}

	if err := stateDatabase(run, scan); err != nil {
		return fmt.Errorf("%s: %w", scan.image, err)
	}

	if err := noteStatements(run, scan); err != nil {
		return fmt.Errorf("%s: %w", scan.image, err)
	}

	for _, r := range results {
		r.WithAnalysisTarget(sarif.NewSimpleArtifactLocation(scan.image))
	}

	run.Results = results

	invocation.WithExecutionSuccessful(true)

	return nil
}
