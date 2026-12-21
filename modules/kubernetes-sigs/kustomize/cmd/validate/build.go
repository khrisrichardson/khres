// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/siderolabs/talos/pkg/fleet"

	"dagger/kustomize-validate/internal/dagger/clients/kustomize"
)

// build is the name Build's receipt gives the check that judged, which runs
// kustomize but judges with this module's own code.
const build = "kustomize-validate build"

// kustomizationBuilds fills run, Build's receipt, from the kustomizations of
// src, and returns why it could not run, if it could not.
func kustomizationBuilds(ctx context.Context, src *core.Directory, run *sarif.Run) error {
	k := kustomize.New()

	roots, err := k.Kustomizations(ctx, src)
	if err != nil {
		return err
	}

	fleets, err := fleet.Find(ctx, src)
	if err != nil {
		return err
	}

	built, orphans := byBuilder(roots, fleets)

	rejected := map[string]string{}
	patches := &patchChanges{changed: map[patchAt]bool{}}

	for _, dir := range built {
		output, err := k.BuildKustomization(ctx, src, dir)
		if said, ok := rejection(err); ok {
			rejected[dir] = said

			continue
		}

		if err != nil {
			return err
		}

		if err := patches.compare(ctx, k, src, dir, output); err != nil {
			return err
		}
	}

	judgeBuilds(run, built, orphans, rejected, patches.unchanged())

	return nil
}

// rejection returns what a build said when err is its exec failing, as
// kustomize rejecting the kustomization fails it. Any other error, such as
// the engine failing to run it, is not one and tells nothing of the
// kustomization.
func rejection(err error) (said string, ok bool) {
	exec, ok := errors.AsType[*core.ExecError](err)
	if !ok {
		return "", false
	}

	return exec.Stderr, true
}

// judgeBuilds fills run with what Build examined, the kustomizations built
// and those nothing builds, and what it found: each orphan, each built
// kustomization rejected, with what its build said, and each targeted patch
// unchanged, one that changes no build that reaches it.
func judgeBuilds(
	run *sarif.Run, built, orphans []string, rejected map[string]string, unchanged []patchAt,
) {
	run.Results = []*sarif.Result{}

	for _, dir := range built {
		run.AddDistinctArtifact(dir)

		if said, ok := rejected[dir]; ok {
			run.Results = append(run.Results, kustomizationResult("build-fails", dir,
				"kustomize build fails: "+said))
		}
	}

	for _, dir := range orphans {
		run.AddDistinctArtifact(dir)
		run.Results = append(run.Results, kustomizationResult("unbuilt-kustomization", dir,
			"no node of its Talos fleet builds on it, so nothing builds it"))
	}

	for _, p := range unchanged {
		run.Results = append(run.Results, sarif.NewRuleResult("patch-changes-nothing").
			WithMessage(sarif.NewTextMessage(fmt.Sprintf("%s[%d] changes nothing in any build "+
				"that reaches it: its target selects no resource, or what it sets is already so",
				p.patch.Field, p.patch.Index))).
			WithLocations([]*sarif.Location{sarif.NewLocationWithPhysicalLocation(
				sarif.NewPhysicalLocation().
					WithArtifactLocation(sarif.NewSimpleArtifactLocation(p.file)).
					WithRegion(sarif.NewRegion().WithStartLine(p.patch.Line)))}))
	}

	run.Invocations[0].WithExecutionSuccessful(true)
}

// kustomizationResult returns a result of rule at the kustomization in dir.
func kustomizationResult(rule, dir, message string) *sarif.Result {
	return sarif.NewRuleResult(rule).
		WithMessage(sarif.NewTextMessage(message)).
		WithLocations([]*sarif.Location{sarif.NewLocationWithPhysicalLocation(
			sarif.NewPhysicalLocation().
				WithArtifactLocation(sarif.NewSimpleArtifactLocation(dir)))})
}
