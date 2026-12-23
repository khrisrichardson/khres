// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"fmt"

	"dagger.io/dagger/core"

	"dagger/transform/internal/dagger"
	"dagger/transform/internal/dagger/clients/taplo"
)

// taploConfigs are the names taplo gives its configuration file.
var taploConfigs = []string{".taplo.toml", "taplo.toml"}

// jsonNull is the type a JSON schema gives a value that may be null.
const jsonNull = "null"

// taploFormat formats every hand-written TOML file. It fails when taplo would
// ignore part of its configuration, so files are never formatted with settings
// nobody chose.
func taploFormat(ctx context.Context, source *dagger.Directory) (*dagger.Changeset, error) {
	if err := taploConfigured(ctx, source); err != nil {
		return nil, err
	}

	return authored(ctx, source, "**/*.toml", func(files []string) *dagger.Changeset {
		args := append([]string{"--colors", "never", "fmt"}, files...)

		return taplo.New(taplo.TaploOpts{Source: source, Args: args}).Changes()
	})
}

// taploConfigured fails when taplo would ignore the configuration at the root of
// source, or part of it. taplo itself then uses its defaults and exits 0: with a
// warning for a file it cannot read, and with no word of a misspelled formatting
// option. So taplo lints the file by the schema taplo prints of it, closed.
func taploConfigured(ctx context.Context, source *dagger.Directory) error {
	const schemaFile = "schema.json"

	for _, name := range taploConfigs {
		found, err := source.Exists(ctx, name)
		if err != nil {
			return err
		}

		if !found {
			continue
		}

		printed, err := taplo.New(taplo.TaploOpts{Args: []string{"config", "schema"}}).Run(ctx)
		if err != nil {
			return fmt.Errorf("print the schema of %s: %w", name, err)
		}

		schema, err := closedSchema([]byte(printed))
		if err != nil {
			return fmt.Errorf("the schema of %s: %w", name, err)
		}

		judged := core.NewDirectory().
			WithFile(name, source.File(name)).
			WithNewFile(schemaFile, string(schema))

		err = taplo.New(taplo.TaploOpts{Source: judged, Args: []string{
			"--colors", "never", "lint", "--no-auto-config",
			"--schema", "file://" + mount + "/" + schemaFile, name,
		}}).Check(ctx)
		if err != nil {
			return fmt.Errorf("taplo would ignore settings of %s: %w", name, err)
		}
	}

	return nil
}

// closedSchema returns schema, a JSON schema, refusing each property its objects
// do not name, unless it says what others may hold. It also puts the one type an
// optional value has in place of the choice between that and null, which TOML
// has not, so that an error names the property and not the choice.
func closedSchema(schema []byte) ([]byte, error) {
	var root any
	if err := json.Unmarshal(schema, &root); err != nil {
		return nil, err
	}

	return json.Marshal(closed(root))
}

// closed returns node, a part of a JSON schema, as closedSchema describes.
func closed(node any) any {
	switch node := node.(type) {
	case []any:
		for i := range node {
			node[i] = closed(node[i])
		}
	case map[string]any:
		if only, ok := optional(node); ok {
			return closed(only)
		}

		for key := range node {
			node[key] = closed(node[key])
		}

		_, named := node["properties"].(map[string]any)
		if _, others := node["additionalProperties"]; named && !others {
			node["additionalProperties"] = false
		}
	}

	return node
}

// optional returns the schema of what node holds when it is not null, if node is
// a choice between the two.
func optional(node map[string]any) (any, bool) {
	choices, ok := node["anyOf"].([]any)
	if !ok || len(choices) != 2 {
		return nil, false
	}

	for i, choice := range choices {
		if choice, ok := choice.(map[string]any); ok && choice["type"] == jsonNull {
			return choices[1-i], true
		}
	}

	return nil, false
}
