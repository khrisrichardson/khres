// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"maps"
	"slices"

	"dagger.io/dagger/core"
	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/treetest"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
)

const (
	// treesPackage adapts Dagger's trees to the engine's ports.
	treesPackage = "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/" +
		"engine/tree/directory"
	// ruleTreesDiffer is the rule of each of Trees' findings.
	ruleTreesDiffer = "trees-differ"
)

// Trees fails when Dagger's trees differ from the engine's contract of a tree.
//
// The engine reads a tree, and a change to one, through ports that Dagger's
// Directory and a tree on the host both implement. Go tests hold the host's to
// treetest's cases, which need no engine. This check holds Dagger's to the same
// ones: what a planted tree and a change to it read as.
//
// Its receipt examines the package that adapts Dagger's trees, and finds each
// case where it differs.
//
// +check
func (*Validate) Trees(ctx context.Context) error {
	return keep(ctx, "validate trees", func(run *sarif.Run) error {
		before, after := treetest.Trees()
		wrong := treetest.Judge(ctx, directory.Changes{
			Changeset: filesOf(after).Changes(filesOf(before)),
		})

		outcome.Reported(run, outcome.KindGoPackage, treesPackage)
		judge(run, treesFindings(wrong))

		return nil
	})
}

// treesFindings returns a finding for each of wrong, what differs.
func treesFindings(wrong []string) []finding {
	found := make([]finding, 0, len(wrong))
	for _, message := range wrong {
		found = append(found, finding{treesPackage, ruleTreesDiffer, message})
	}

	return found
}

// filesOf returns a directory of files, each by its path with its contents.
func filesOf(files map[string]string) *core.Directory {
	d := core.NewDirectory()
	for _, name := range slices.Sorted(maps.Keys(files)) {
		d = d.WithNewFile(name, files[name])
	}

	return d
}
