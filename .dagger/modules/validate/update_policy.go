// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"slices"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/requirements"

	"dagger/validate/internal/dagger"
)

// updatePolicyFile is the workspace's update policy, from its root.
const updatePolicyFile = "update-policy.yaml"

// updatePolicyFiles is what UpdatePolicy reads: the policy, and what finding the
// marked pins and the requirements of each go.mod reads.
var updatePolicyFiles = declaration.Files{
	Inputs: slices.Concat(
		pins.MarkedPatterns, requirements.Patterns,
		[]string{updatePolicyFile, declaration.AttributesFiles}),
}

// UpdatePolicy fails when update-policy.yaml has a rule that nothing it moves matches.
//
// What it moves are the marked pins, and the modules each go.mod requires.
//
// transform/pins, which moves the pins, refuses such a rule, since a misspelled
// name would leave its pins to another rule unseen. It follows the network, so
// it runs on a schedule and no change runs it: a change that removes the last pin
// a rule names, or misspells one, would stop the updates only once merged.
//
// It also fails on a rule the updates cannot read. It does not find a rule whose
// pins all have a Transformer of their own, which states what they move to, nor two
// pins of one source that the policy tells apart.
//
// Its receipt examines the policy, and finds each rule and each name in one that
// matches no pin. A workspace without a policy has nothing to examine, so the
// check could not run there.
// +check
func (*Validate) UpdatePolicy(ctx context.Context, ws *dagger.Workspace) error {
	src := updatePolicyFiles.Source(ws)

	return keep(ctx, "validate update-policy", func(run *sarif.Run) error {
		found, err := unmatchedRules(ctx, treedirectory.Tree{Directory: src})
		if err != nil {
			return err
		}

		outcome.Reported(run, outcome.KindFile, updatePolicyFile)
		judge(run, found)

		return nil
	})
}

// unmatchedRules returns a finding for each thing wrong with source's update policy: a
// rule that cannot be read, or that names what no marked pin of source, nor a requirement
// of a go.mod, is.
func unmatchedRules(ctx context.Context, source tree.Tree) ([]checks.Finding, error) {
	contents, err := source.Contents(ctx, updatePolicyFile)
	if err != nil {
		return nil, err
	}

	stated, wrong := policy.Read(contents)
	if wrong == nil {
		marked, err := pins.Marked(ctx, source)
		if err != nil {
			return nil, err
		}

		required, err := requirements.Pins(ctx, source)
		if err != nil {
			return nil, err
		}

		wrong = stated.Unmatched(append(marked, required...))
	}

	found := []checks.Finding{}

	for _, each := range apart(wrong) {
		found = append(found, checks.Finding{
			URI: updatePolicyFile, Rule: "update-policy", Message: each.Error(),
		})
	}

	return found, nil
}

// apart returns the errors err joins, err alone when it joins none, or none when it
// is nil.
func apart(err error) []error {
	if err == nil {
		return nil
	}

	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		return joined.Unwrap()
	}

	return []error{err}
}
