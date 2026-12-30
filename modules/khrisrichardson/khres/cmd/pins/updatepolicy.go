// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"slices"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/requirements"

	"dagger/pins/internal/dagger"
)

// updatePolicyRule is the rule of an update policy with a rule that does nothing.
const updatePolicyRule = "update-policy"

// updatePolicyFiles is what UpdatePolicy reads: the policy, and what finding the
// marked pins and the requirements of each go.mod reads.
var updatePolicyFiles = declaration.Files{
	Inputs: slices.Concat(
		khrespins.MarkedPatterns, requirements.Patterns,
		[]string{policy.File, declaration.AttributesFiles}),
}

// UpdatePolicy fails when update-policy.yaml has a rule that no pin or requirement matches.
//
// A misspelled name leaves the pins it was meant for to another rule, or to none, and
// nothing else says so: a lookup, apply and floors go by the rules that match. So a hold
// with a wrong name holds nothing. A name whose last pin was removed is found too.
//
// A rule matches the marked pins, and the modules each go.mod requires, indirect ones too,
// since floors goes by a rule for those. A rule that cannot be read is found as well.
//
// Its receipt examines the policy, and finds each rule and each name in one that
// matches nothing. A workspace without a policy has nothing to examine, so the
// check could not run there.
// +check
func (*Pins) UpdatePolicy(ctx context.Context, ws *dagger.Workspace) error {
	return updatePolicy(ctx, treedirectory.Tree{Directory: updatePolicyFiles.Source(ws)})
}

// updatePolicy is UpdatePolicy of source.
func updatePolicy(ctx context.Context, source tree.Tree) error {
	version, err := module.Version(ctx)
	run := outcome.NewRun("pins update-policy", version)

	if err == nil {
		var found []finding
		if found, err = unmatchedRules(ctx, source); err == nil {
			outcome.Reported(run, outcome.KindFile, policy.File)
			judge(run, found)
		}
	}

	if err != nil {
		outcome.Failed(run, declaration.Explain(err))
	}

	outcome.Record(ctx, run)

	return outcome.Err(run)
}

// unmatchedRules returns a finding for each thing wrong with source's update policy: a
// rule that cannot be read, or that names what no marked pin of source, nor a requirement
// of a go.mod, is.
func unmatchedRules(ctx context.Context, source tree.Tree) ([]finding, error) {
	contents, err := source.Contents(ctx, policy.File)
	if err != nil {
		return nil, err
	}

	stated, wrong := policy.Read(contents)
	if wrong == nil {
		marked, err := khrespins.Marked(ctx, source)
		if err != nil {
			return nil, err
		}

		required, err := requirements.Pins(ctx, source)
		if err != nil {
			return nil, err
		}

		wrong = stated.Unmatched(append(marked, required...))
	}

	found := []finding{}

	for _, each := range apart(wrong) {
		found = append(found, finding{
			uri: policy.File, rule: updatePolicyRule, message: each.Error(),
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
