// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package action presents a composite GitHub action to actionlint.
//
// actionlint reads workflows, and of an action only its inputs and outputs, so
// it checks no step of a composite action. Read returns a workflow of one job
// that has the action's steps, which actionlint checks as any other's, and
// that says where in the action's file a place in that workflow is.
//
// It registers the composite actions of the workspace with the engine's
// discovery too, as Files, a collection, each action an item a check runs for
// on its own.
//
// It rests on the engine's discovery and tree packages, and reads a tree.Tree,
// with no Dagger in it.
package action

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// Files are the workspace's composite actions, each keyed by the path of its
// action.yml or action.yaml, wherever in the workspace that is. One that does
// not parse is among them, for its check to say so. An item reads its own file.
const Files = "actionlint:composite-actions"

// patterns are the files GitHub reads an action's metadata from.
var patterns = []string{"**/action.yml", "**/action.yaml"}

//nolint:gochecknoinits // an owner registers its collection in init, as a database/sql driver does
func init() {
	discovery.Register(&discovery.Discovery{
		StandsIn: Files,
		From:     patterns,
		Within:   patterns,
		Items:    items,
	})
}

// composite is what an action's metadata says it runs with when it has steps.
const composite = "composite"

// items returns the composite actions of source, each keyed by its path and
// reading itself.
func items(ctx context.Context, source tree.Tree) (map[string][]string, error) {
	files, err := source.Matching(ctx, patterns)
	if err != nil {
		return nil, err
	}

	out := map[string][]string{}

	for _, f := range files {
		contents, err := source.Contents(ctx, f)
		if err != nil {
			return nil, err
		}

		var m metadata
		if err := yaml.Unmarshal([]byte(contents), &m); err != nil || m.Runs.Using == composite {
			out[f] = []string{tree.Exactly(f)}
		}
	}

	return out, nil
}

// metadata is what is read of an action's metadata.
type metadata struct {
	Inputs map[string]any `yaml:"inputs"`
	Runs   struct {
		Using string `yaml:"using"`
	} `yaml:"runs"`
}

// indent is how far a step's lines are moved to the right, so that they are
// inside the workflow's job however little the action indents them.
const indent = "  "

// Workflow is a workflow that has the steps of a composite action.
type Workflow struct {
	// Contents is the workflow's file.
	Contents string
	// before is how many lines of the action's file come before the steps, less
	// how many of the workflow's do.
	before int
}

// Read returns the workflow of one job that has the steps of the composite
// action whose metadata is contents. It takes the action's inputs, so that a
// step's use of one the action does not have is a problem. It fails when the
// metadata does not parse, or its steps are not a block sequence, which is what
// keeps each step's lines as they are in the action.
func Read(contents string) (*Workflow, error) {
	var (
		m        metadata
		document yaml.Node
	)

	if err := errors.Join(
		yaml.Unmarshal([]byte(contents), &m), yaml.Unmarshal([]byte(contents), &document),
	); err != nil {
		return nil, fmt.Errorf("read the action's metadata: %w", err)
	}

	if m.Runs.Using != composite {
		return nil, fmt.Errorf("the action runs using %q, want %s", m.Runs.Using, composite)
	}

	lines := strings.SplitAfter(contents, "\n")

	runs, afterRuns := value(document.Content[0], "runs", len(lines)+1)

	steps, end := value(runs, "steps", afterRuns)
	if steps == nil || steps.Kind != yaml.SequenceNode || steps.Style&yaml.FlowStyle != 0 {
		return nil, errors.New("the action's steps are not a block sequence, one step to a \"- \"")
	}

	inputs := map[string]map[string]string{}
	for name := range m.Inputs {
		inputs[name] = map[string]string{"type": "string"}
	}

	// JSON is YAML on one line.
	on, err := json.Marshal(map[string]any{"workflow_call": map[string]any{"inputs": inputs}})
	if err != nil {
		return nil, fmt.Errorf("write the action's inputs: %w", err)
	}

	head := "on: " + string(on) + "\njobs:\n action:\n  runs-on: ubuntu-latest\n  steps:\n"

	var b strings.Builder

	b.WriteString(head)

	for _, line := range lines[steps.Line-1 : end-1] {
		if strings.TrimSpace(line) != "" {
			b.WriteString(indent)
		}

		b.WriteString(line)
	}

	return &Workflow{Contents: b.String(), before: steps.Line - 1 - strings.Count(head, "\n")}, nil
}

// value returns the value of key in mapping, and the line of the key after it,
// or end when it is the last. It returns nil when mapping has no such key.
func value(mapping *yaml.Node, key string, end int) (node *yaml.Node, after int) {
	if mapping == nil || mapping.Kind != yaml.MappingNode {
		return nil, end
	}

	// A mapping's content is each key followed by its value.
	const pair = 2

	for i := 0; i < len(mapping.Content); i += pair {
		if mapping.Content[i].Value != key {
			continue
		}

		if i+pair < len(mapping.Content) {
			end = mapping.Content[i+pair].Line
		}

		return mapping.Content[i+1], end
	}

	return nil, end
}

// Place returns the line and column of the action's file that line and column
// of the workflow are.
func (w *Workflow) Place(line, column int) (actionLine, actionColumn int) {
	return max(line+w.before, 1), max(column-len(indent), 1)
}
