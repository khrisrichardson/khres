// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"

	"dagger/kustomize-validate/internal/dagger/clients/kustomize"
)

// reproducible is the name Reproducible's receipt gives the check that
// judged, which runs no tool but this module's own code.
const reproducible = "kustomize-validate reproducible"

// errNoFunction is why Reproducible could not run for a module that holds no
// KRM function.
var errNoFunction = errors.New("holds no KRM function")

// builds is what one function's two builds gave: the digests of its
// binaries and of its images, the ordinary build's first.
type builds struct {
	// root is the repository path of the function's module.
	root     string
	binaries []string
	images   []string
}

// reproducibility fills run, Reproducible's receipt, from the KRM function of
// src whose Go module is in module, built twice, and returns why it could not
// run, if it could not.
func reproducibility(
	ctx context.Context, src *core.Directory, module string, run *sarif.Run,
) error {
	found, err := kustomize.New().Functions(ctx, src)
	if err != nil {
		return err
	}

	// src holds the modules this one is built with, which may hold functions
	// of their own.
	for i := range found {
		root, err := found[i].Root(ctx)
		if err != nil {
			return err
		}

		if root != module {
			continue
		}

		built, err := buildTwice(ctx, &found[i], module)
		if err != nil {
			return err
		}

		return judge(run, built)
	}

	return fmt.Errorf("%s: %w", module, errNoFunction)
}

// buildTwice builds f, whose module is in root, twice and returns what each
// build gave.
func buildTwice(
	ctx context.Context, f *kustomize.KustomizeKrmFunction, root string,
) (builds, error) {
	b := f.Builds()

	binaries, err := b.Binaries(ctx)
	if err != nil {
		return builds{}, err
	}

	images, err := b.Images(ctx)
	if err != nil {
		return builds{}, err
	}

	return builds{root: root, binaries: binaries, images: images}, nil
}

// judge fills run from b, a function's two builds, and returns why it could
// not run, if it could not. What it examined is the function's module; what it
// found is its binary or image, when its two builds differ. A function without
// two of each was not built twice, which leaves nothing to compare.
func judge(run *sarif.Run, b builds) error {
	run.Results = []*sarif.Result{}
	// The builds were handed the module, and do not say what of it they read.
	outcome.Given(run, outcome.KindDirectory, b.root)

	if len(b.binaries) != 2 || len(b.images) != 2 {
		return fmt.Errorf("%s: %d binaries and %d images, not two of each",
			b.root, len(b.binaries), len(b.images))
	}

	if b.binaries[0] != b.binaries[1] {
		run.Results = append(run.Results, differs(b.root, "binary", b.binaries))
	}

	if b.images[0] != b.images[1] {
		run.Results = append(run.Results, differs(b.root, "image", b.images))
	}

	run.Invocations[0].WithExecutionSuccessful(true)

	return nil
}

// differs returns the result of root's two builds giving the two digests of
// what, its binary or its image.
func differs(root, what string, digests []string) *sarif.Result {
	return sarif.NewRuleResult(what + "-differs").
		WithMessage(sarif.NewTextMessage(fmt.Sprintf("its ordinary build gave %s %s, "+
			"a build from scratch %s", what, digests[0], digests[1]))).
		WithLocations([]*sarif.Location{sarif.NewLocationWithPhysicalLocation(
			sarif.NewPhysicalLocation().
				WithArtifactLocation(sarif.NewSimpleArtifactLocation(root)))})
}
