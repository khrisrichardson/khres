// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"
	"golang.org/x/mod/modfile"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"

	"dagger/go-generate/internal/dagger"
	gotool "dagger/go-generate/internal/dagger/clients/golang"
)

const (
	// updater is the generator that movedElsewhere has move nothing.
	updater = "update"

	// ruleMoved is a generator that moved a requirement something else moves.
	ruleMoved = "requirement-moved"

	// heldModule is what the planted module requires, at heldVersion, which newer
	// releases have long followed.
	heldModule  = "golang.org/x/sync"
	heldVersion = "v0.16.0"

	heldGoMod = "module example.com/planted\n\ngo 1.26.0\n\nrequire " +
		heldModule + " " + heldVersion + "\n"
	heldProgram = "package main\n\nimport \"golang.org/x/sync/errgroup\"\n\n" +
		"func main() { _ = new(errgroup.Group).Wait() }\n"
)

// errNotTried is why the check says nothing when nothing would have moved.
var errNotTried = errors.New(
	"update moved nothing without movedElsewhere either, so leaving it proves nothing")

// Held fails when a generator moves a requirement that movedElsewhere leaves to others.
//
// It fails too when it could not tell.
//
// Something else then says which version a requirement stays at, so one that a generator
// moves goes past what holds it. So this runs tidy and then update, the generators that
// rewrite a module's requirements, on a planted module that requires an old release. It
// also runs update without the setting, which must move that requirement: if it does
// not, the check could not run. It does not read the workspace.
//
// Its receipt examines each generator, and finds each that moved the requirement.
// +check
func (g *GoGenerate) Held(ctx context.Context) error {
	version, err := gotool.New().Pinned(ctx)
	run := outcome.NewRun("go-generate held", version)

	if err == nil {
		err = g.judgeHeld(ctx, run)
	}

	if err != nil {
		outcome.Failed(run, declaration.Explain(err))
	}

	outcome.Record(ctx, run)

	return outcome.Err(run)
}

// generator is a generator of this module, by its name.
type generator struct {
	name string
	run  func(context.Context, *dagger.Workspace) (*dagger.Changeset, error)
}

// judgeHeld fills run with the generators that may move a requirement, and those that
// move the planted one, and returns why it could not tell, if it could not.
func (g *GoGenerate) judgeHeld(ctx context.Context, run *sarif.Run) error {
	left, moves := *g, *g
	left.MovedElsewhere, moves.MovedElsewhere = true, false

	planted := core.NewDirectory().
		WithNewFile(declaration.Config, "").
		WithNewFile(goModFile, heldGoMod).
		WithNewFile(mainFile, heldProgram)

	_, at, err := requiredAfter(ctx, planted, generator{updater, moves.Update})
	if err != nil {
		return err
	}

	if at == heldVersion {
		return errNotTried
	}

	run.Results = []*sarif.Result{}

	for _, next := range []generator{{"tidy", left.Tidy}, {updater, left.Update}} {
		after, at, err := requiredAfter(ctx, planted, next)
		if err != nil {
			return err
		}

		outcome.Reported(run, outcome.KindDaggerFunction, "dag://#GoGenerate."+next.name)

		if at != heldVersion {
			run.Results = append(run.Results, sarif.NewRuleResult(ruleMoved).
				WithLevel("error").
				WithMessage(sarif.NewTextMessage(fmt.Sprintf(
					"%s moved %s from %s to %s", next.name, heldModule, heldVersion, at))).
				AddLocation(sarif.NewLocationWithPhysicalLocation(sarif.NewPhysicalLocation().
					WithArtifactLocation(sarif.NewSimpleArtifactLocation(goModFile)))))

			continue
		}

		planted = after
	}

	run.Invocations[0].WithExecutionSuccessful(true)

	return nil
}

// requiredAfter returns the planted module as next leaves it, and the version it then
// requires of heldModule.
func requiredAfter(
	ctx context.Context, planted *dagger.Directory, next generator,
) (after *dagger.Directory, version string, err error) {
	changes, err := next.run(ctx, planted.AsWorkspace())
	if err != nil {
		return nil, "", fmt.Errorf("%s: %w", next.name, err)
	}

	after = changes.After()

	contents, err := after.File(goModFile).Contents(ctx)
	if err != nil {
		return nil, "", fmt.Errorf("read what %s wrote: %w", next.name, err)
	}

	parsed, err := modfile.Parse(goModFile, []byte(contents), nil)
	if err != nil {
		return nil, "", fmt.Errorf("read what %s wrote: %w", next.name, err)
	}

	for _, required := range parsed.Require {
		if required.Mod.Path == heldModule {
			return after, required.Mod.Version, nil
		}
	}

	return nil, "", fmt.Errorf("%s dropped the requirement of %s", next.name, heldModule)
}
