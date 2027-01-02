// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package conflicts judges whether two of a workspace's generators own the same of a
// file, for the module's Conflicts check, from any tree. Which generators there are,
// its caller says.
package conflicts

import (
	"context"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
)

// Files is what the check reads: every file, since a generator may own any, and the
// modules, whose generators Dagger finds.
var Files = declaration.Files{Inputs: declaration.AllFiles, DaggerModules: true}

// Check is the check as a value.
var Check = &checks.Check{
	Name:  "reconcile conflicts",
	Files: model.Files(Files),
	Needs: "Dagger's list of the workspace's generators",
}

// Judge returns the judgment of what generators, by name, declare they write in
// source: it examines each file one claims, and finds each conflict, at its file. Where they
// claim none it examines the workspace's configuration, which says which modules have the
// generators. Its error is why it could not read a claim.
func Judge(
	ctx context.Context, source tree.Tree, generators ownership.Declarations,
) (*checks.Judgment, error) {
	claimed, conflicts, err := generators.Conflicts(ctx, source)
	if err != nil {
		return nil, err
	}

	if len(claimed) == 0 {
		claimed = []string{declaration.Config}
	}

	judgment := &checks.Judgment{Kind: outcome.KindFile, Examined: claimed}

	for _, c := range conflicts {
		judgment.Found = append(judgment.Found, checks.Finding{
			URI: c.File, Rule: "claims-conflict", Message: c.Message,
		})
	}

	return judgment, nil
}
