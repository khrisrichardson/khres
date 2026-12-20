// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"sync"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"dagger.io/dagger/core"

	gomodule "github.com/khrisrichardson/khres/modules/golang/go/pkg/module"

	"dagger/kustomize-validate/internal/dagger/clients/kustomize"
)

// reproducible is the name Reproducible's receipt gives the check that
// judged, which runs no tool but this module's own code.
const reproducible = "kustomize-validate reproducible"

// builds is what one function's two builds gave: the digests of its
// binaries and of its images, the ordinary build's first.
type builds struct {
	// root is the repository path of the function's module.
	root     string
	binaries []string
	images   []string
}

// reproducibility fills run, Reproducible's receipt, from the KRM functions
// of src, each built twice, and returns why it could not run, if it could not.
func reproducibility(ctx context.Context, src *core.Directory, run *sarif.Run) error {
	found, err := kustomize.New().Functions(ctx, src)
	if err != nil {
		return err
	}

	built, err := buildAll(ctx, found)
	if err != nil {
		return err
	}

	return judge(run, built)
}

// buildAll builds each function twice, all at once, and returns what each
// build gave, in the order of found. Each function builds from the Go module
// at its root, so the functions are built as their modules are.
func buildAll(ctx context.Context, found []kustomize.KustomizeKrmFunction) ([]builds, error) {
	byRoot := map[string]*kustomize.KustomizeKrmFunction{}
	roots := make([]string, 0, len(found))
	mods := make([]gomodule.GoModule, 0, len(found))

	for i := range found {
		root, err := found[i].Root(ctx)
		if err != nil {
			return nil, err
		}

		byRoot[root] = &found[i]
		roots = append(roots, root)
		mods = append(mods, gomodule.GoModule{Path: root})
	}

	var mu sync.Mutex

	got := map[string]builds{}

	err := gomodule.Each(ctx, mods, func(ctx context.Context, m gomodule.GoModule) error {
		b := byRoot[m.Path].Builds()

		binaries, err := b.Binaries(ctx)
		if err != nil {
			return err
		}

		images, err := b.Images(ctx)
		if err != nil {
			return err
		}

		mu.Lock()
		defer mu.Unlock()

		got[m.Path] = builds{root: m.Path, binaries: binaries, images: images}

		return nil
	})
	if err != nil {
		return nil, err
	}

	out := make([]builds, len(roots))
	for i, root := range roots {
		out[i] = got[root]
	}

	return out, nil
}

// judge fills run from built, each function's two builds, and returns why it
// could not run, if it could not. What it examined is each function's module;
// what it found is each binary or image whose two builds differ. A function
// without two of each was not built twice, which leaves nothing to compare.
func judge(run *sarif.Run, built []builds) error {
	run.Results = []*sarif.Result{}

	for _, b := range built {
		run.AddDistinctArtifact(b.root)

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
