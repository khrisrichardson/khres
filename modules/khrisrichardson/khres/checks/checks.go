// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package checks defines a check, and a generator, as a value, with no Dagger in it,
// so that the Dagger function that is the check and what runs it anywhere else judge
// by the same code. checks/host runs one on a checkout, without Dagger.
//
// It rests on outcome, command, and the engine's tree and declaration model.
package checks

import (
	"context"
	"errors"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/command"
)

// Check is a check of a workspace. It has a Judge or a Needs, and never both, so a
// check that needs Dagger has nothing another place could run half of.
type Check struct {
	// Name is the name its receipt gives it, such as "validate layout".
	Name string
	// Files are what it reads of the workspace.
	Files model.Files
	// Judge judges what place holds. Its error is why the check could not run.
	Judge func(ctx context.Context, place Place) (*Judgment, error)
	// Needs says what the check needs that only Dagger gives it, such as a
	// service, as the end of "it needs".
	Needs string
}

// Place is what a check's Judge, or a generator's Edits, has of where it runs.
type Place struct {
	// Item is the key of the item the check judges, for one that judges each item
	// of the collection its Files name, and "" for any other.
	Item string
	// Tree is the files its Files name, with those the item reads, and no
	// other.
	Tree tree.Tree
	// Runner runs tools.
	Runner command.Runner
}

// Judgment is what a check examined, and what it found there.
type Judgment struct {
	// Kind is what each of Examined is.
	Kind outcome.Kind
	// Examined names each input the check read and judged.
	Examined []string
	// Found is each thing it found.
	Found []Finding
}

// A Finding is what a check found by Rule, at URI: a path of the workspace, or a
// Dagger function's link.
type Finding struct {
	URI, Rule, Message string
}

// Valid fails unless c says how it is judged, or what it needs to be.
func (c *Check) Valid() error {
	switch {
	case c.Name == "":
		return errors.New("a check has no name")
	case c.Judge == nil && c.Needs == "":
		return errors.New("the check has no judge, and does not say what it needs")
	case c.Judge != nil && c.Needs != "":
		return errors.New("the check has a judge, so any place can run it, yet needs " + c.Needs)
	}

	return nil
}

// JudgeIn returns c's judgment of what place holds, or why it could not run: c is not
// valid, needs Dagger, failed, or gave no judgment. Every place runs a check with it.
func (c *Check) JudgeIn(ctx context.Context, place Place) (*Judgment, error) {
	if err := c.Valid(); err != nil {
		return nil, err
	}

	if c.Judge == nil {
		return nil, errors.New("it needs " + c.Needs)
	}

	judgment, err := c.Judge(ctx, place)
	if err != nil {
		return nil, err
	}

	if judgment == nil {
		return nil, errors.New("the check gave no judgment")
	}

	return judgment, nil
}

// Record records j in run, the check's receipt: an artifact for each input, and a
// result for each finding.
func (j *Judgment) Record(run *sarif.Run) {
	outcome.Reported(run, j.Kind, j.Examined...)

	run.Results = make([]*sarif.Result, 0, len(j.Found))

	for _, f := range j.Found {
		run.Results = append(run.Results, sarif.NewRuleResult(f.Rule).
			WithMessage(sarif.NewTextMessage(f.Message)).
			WithLocations([]*sarif.Location{sarif.NewLocationWithPhysicalLocation(
				sarif.NewPhysicalLocation().
					WithArtifactLocation(sarif.NewSimpleArtifactLocation(f.URI)))}))
	}

	run.Invocations[0].WithExecutionSuccessful(true)
}
