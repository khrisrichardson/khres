// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/collection"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/kustomization"

	"dagger/kustomize-validate/internal/dagger/clients/kustomize"
)

// build and basePatches are the names Build's and BasePatches' receipts give
// the check that judged, which runs kustomize but judges with this module's
// own code.
const (
	build       = "kustomize-validate build"
	basePatches = "kustomize-validate base-patches"
)

// rootBuild fills run, Build's receipt, from the root kustomization in root
// of src: its build, and the targeted patches of its own kustomization file,
// which no other build reaches. It returns why it could not run, if it could
// not.
func rootBuild(ctx context.Context, src *core.Directory, root string, run *sarif.Run) error {
	k := kustomize.New()
	rejected := map[string]string{}
	patches := &patchChanges{changed: map[patchAt]bool{}}

	output, err := k.BuildKustomization(ctx, src, root)
	if said, ok := rejection(err); ok {
		rejected[root] = said
		err = nil
	} else if err == nil {
		err = judgeReached(ctx, k, src, root, output, patches, own)
	}

	if err != nil {
		return err
	}

	judgeBuilds(run, []string{root}, rejected, patches.unchanged())

	return nil
}

// baseBuilds fills run, BasePatches' receipt, from the root kustomizations of
// src: the targeted patches of each base, a kustomization another builds on,
// against every root build that reaches it. A root kustomize rejects leaves
// the bases it reaches unjudged, so the run could not run. It returns why it
// could not run, if nothing could be judged at all. A root under one of
// elsewhere, the directories another tool builds, is none of them, and it
// prints which those are.
func baseBuilds(
	ctx context.Context, src *core.Directory, elsewhere []string, run *sarif.Run,
) error {
	found, err := collection.Find(ctx, src, kustomization.Roots)
	if err != nil {
		return err
	}

	left, err := kustomization.LeaveOut(ctx, treedirectory.Tree{Directory: src}, elsewhere)
	if err != nil {
		return err
	}

	for _, l := range left {
		printLines([]string{l.String()})
	}

	k := kustomize.New()
	patches := &patchChanges{changed: map[patchAt]bool{}}
	rejected := map[string]string{}

	var judged []string

	for _, root := range kustomization.Kept(slices.Sorted(maps.Keys(found)), left) {
		output, err := k.BuildKustomization(ctx, src, root)
		if said, ok := rejection(err); ok {
			rejected[root] = said

			err = leaveReached(ctx, src, root, patches)
			if err != nil {
				return err
			}

			continue
		}

		if err != nil {
			return err
		}

		err = judgeReached(ctx, k, src, root, output, patches, bases)
		if err != nil {
			return err
		}

		judged = append(judged, root)
	}

	judgeBases(run, judged, rejected, patches.unchanged())

	return nil
}

// judgeBases fills run with what BasePatches examined, the roots judged, and
// each base's patch unchanged. A root in rejected, with what kustomize said of
// it, was not judged, so it is not examined and the run could not run, naming
// it; what the judged roots found stays in the run beside that.
func judgeBases(run *sarif.Run, judged []string, rejected map[string]string, unchanged []patchAt) {
	judgeBuilds(run, judged, nil, unchanged)

	if len(rejected) == 0 {
		return
	}

	errs := make([]error, 0, len(rejected))
	for _, root := range slices.Sorted(maps.Keys(rejected)) {
		errs = append(errs, fmt.Errorf("kustomize rejects %s, so the patches of the bases it "+
			"reaches cannot be judged: %s", root, rejected[root]))
	}

	// Failed drops the results of a run that cannot vouch for them; these are
	// of roots that built.
	results := run.Results

	outcome.Failed(run, errors.Join(errs...))

	run.Results = results
}

// own and bases pick, of the kustomization files a build reaches, root's own
// first, the root's own and the bases'.
func own(files []string) []string   { return files[:1] }
func bases(files []string) []string { return files[1:] }

// leaveReached leaves out of what patches finds unchanged each targeted patch
// of the bases a build of root reaches, since kustomize rejects root and the
// patch may be there for it.
func leaveReached(
	ctx context.Context, src *core.Directory, root string, patches *patchChanges,
) error {
	files, err := reached(ctx, src, root)
	if err != nil {
		return err
	}

	if len(files) == 0 {
		return fmt.Errorf("%s holds no kustomization", root)
	}

	return patches.leave(ctx, src, bases(files))
}

// judgeReached records in patches which targeted patches of the kustomization
// files a build of root reaches that pick picks, own or bases, change the
// build, whose output is given.
func judgeReached(
	ctx context.Context, k *kustomize.Kustomize, src *core.Directory, root, output string,
	patches *patchChanges, pick func(files []string) []string,
) error {
	files, err := reached(ctx, src, root)
	if err != nil {
		return err
	}

	if len(files) == 0 {
		return fmt.Errorf("%s holds no kustomization", root)
	}

	return patches.compare(ctx, k, src, root, output, pick(files))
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

// judgeBuilds fills run with what Build examined, the kustomizations built,
// and what it found: each rejected, with what its build said, and each
// targeted patch unchanged, one that changes no build that reaches it.
func judgeBuilds(run *sarif.Run, built []string, rejected map[string]string, unchanged []patchAt) {
	run.Results = []*sarif.Result{}

	for _, dir := range built {
		// kustomize does not say what it read of a kustomization.
		outcome.Given(run, outcome.KindDirectory, dir)

		if said, ok := rejected[dir]; ok {
			run.Results = append(run.Results, kustomizationResult("build-fails", dir,
				"kustomize build fails: "+said))
		}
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
