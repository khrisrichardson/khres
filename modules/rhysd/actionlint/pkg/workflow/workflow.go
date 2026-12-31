// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package workflow registers GitHub Actions workflows with the engine's
// discovery.
//
// It registers them as actionlint finds them: Files, the workflows as a
// collection, each workflow an item a check runs for on its own, and Actions,
// the local actions any workflow may use. It names actionlint's configuration
// too.
//
// It rests on the engine's discovery and tree packages, and reads a tree.Tree,
// with no Dagger in it.
package workflow

import (
	"context"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// Files are the workspace's GitHub Actions workflows, each keyed by its path:
// every file of .github/workflows that actionlint takes for one, by its
// extension, generated or not, since a generated workflow runs as any other
// does. An item reads its own file, and those of the workflows its jobs call,
// whose inputs, secrets and outputs actionlint checks each call against.
const Files = "actionlint:workflows"

// Actions are the local actions a workflow may use, whose action.yml says what
// inputs a step that uses one may pass.
const Actions = ".github/actions/**"

// Configuration is the file actionlint reads its configuration from, such as
// the labels of self-hosted runners: .github/actionlint.yaml, or
// .github/actionlint.yml when there is none. It is a glob, since a workspace
// need have neither.
const Configuration = ".github/actionlint.y*ml"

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
// itself and the workflows of source its jobs call.
func items(ctx context.Context, source tree.Tree) (map[string][]string, error) {
	files, err := source.Matching(ctx, patterns)
	if err != nil {
		return nil, err
	}

	out := make(map[string][]string, len(files))

	for _, f := range files {
		contents, err := source.Contents(ctx, f)
		if err != nil {
			return nil, err
		}

		out[f] = []string{f}

		for _, c := range called(contents) {
			// A call of a workflow that is not there is actionlint's to report.
			if slices.Contains(files, c) && !slices.Contains(out[f], c) {
				out[f] = append(out[f], c)
			}
		}

		slices.Sort(out[f])
		out[f] = tree.EachExactly(out[f])
	}

	return out, nil
}

// called returns the paths of the workflows of its own repository the jobs of
// a workflow, whose file holds contents, call: each job's uses that starts
// with ./, as GitHub writes one. What does not parse as a workflow calls none
// here, and is actionlint's to report, which reads the file itself.
func called(contents string) []string {
	var parsed struct {
		Jobs map[string]struct {
			Uses any `yaml:"uses"`
		} `yaml:"jobs"`
	}

	// A file that parses in part still gives the calls it could read.
	_ = yaml.Unmarshal([]byte(contents), &parsed)

	var paths []string

	for _, job := range parsed.Jobs {
		uses, _ := job.Uses.(string)
		if p, ok := strings.CutPrefix(uses, "./"); ok {
			paths = append(paths, p)
		}
	}

	return paths
}
