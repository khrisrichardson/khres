// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package workflow registers GitHub Actions workflows with the engine's
// discovery.
//
// It registers them as actionlint finds them: Files, the workflows as a
// collection, each workflow an item a check runs for on its own, and Actions,
// the local actions any workflow may use.
//
// It rests on the engine's discovery and tree packages, and reads a tree.Tree,
// with no Dagger in it.
package workflow

import (
	"context"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/discovery"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/tree"
)

// Files are the workspace's GitHub Actions workflows, each keyed by its path:
// every file of .github/workflows that actionlint takes for one, by its
// extension, generated or not, since a generated workflow runs as any other
// does. An item reads its own file.
const Files = "actionlint:workflows"

// Actions are the local actions a workflow may use, whose action.yml says what
// inputs a step that uses one may pass.
const Actions = ".github/actions/**"

// patterns are the files actionlint takes for workflows when it finds them
// itself: the YAML files directly in .github/workflows.
var patterns = []string{".github/workflows/*.yaml", ".github/workflows/*.yml"}

//nolint:gochecknoinits // an owner registers its collection in init, as a database/sql driver does
func init() {
	discovery.Register(&discovery.Discovery{
		StandsIn: Files,
		From:     patterns,
		Within:   patterns,
		Items:    items,
	})
}

// items returns the workflows of source, each keyed by its path and reading
// only itself.
func items(ctx context.Context, source tree.Tree) (map[string][]string, error) {
	files, err := source.Matching(ctx, patterns)
	if err != nil {
		return nil, err
	}

	out := make(map[string][]string, len(files))
	for _, f := range files {
		out[f] = []string{f}
	}

	return out, nil
}
