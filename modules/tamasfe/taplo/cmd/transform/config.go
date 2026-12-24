// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"dagger.io/dagger/core"

	"dagger/taplo-transform/internal/dagger"
	"dagger/taplo-transform/internal/dagger/clients/taplo"
)

// configs are the names taplo gives its configuration file.
var configs = []string{".taplo.toml", "taplo.toml"}

// mount is where the taplo module mounts its source.
const mount = "/mnt"

// schemaFile is where a judged file finds the schema.
const schemaFile = "schema.json"

// jsonNull is the type a JSON schema gives a value that may be null.
const jsonNull = "null"

// configured fails when taplo would ignore the configuration at the root of
// source, or part of it. taplo itself then uses its defaults and exits 0: with a
// warning for a file it cannot read, and with no word of a misspelled formatting
// option. So taplo lints the file by the schema taplo prints of it, closed.
func configured(ctx context.Context, source *dagger.Directory) error {
	for _, name := range configs {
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

		judged := core.NewDirectory().WithNewFile(schemaFile, string(schema))

		if err := judge(ctx, judged.WithFile(name, source.File(name)), name); err != nil {
			return fmt.Errorf("taplo would ignore settings of %s: %w", name, err)
		}

		// A release may print a schema that closedSchema does not close, by which
		// every setting would pass. So a misspelled one must fail by it.
		judged = judged.WithNewFile(name, "[formatting]\nno_such_option = true\n")
		if judge(ctx, judged, name) == nil {
			return errors.New("the schema taplo prints of its configuration no longer refuses " +
				"a setting it does not name: mend closedSchema")
		}
	}

	return nil
}

// judge has taplo lint the file called name in source by the schema beside it.
func judge(ctx context.Context, source *dagger.Directory, name string) error {
	return taplo.New(taplo.TaploOpts{Source: source, Args: []string{
		"--colors", "never", "lint", "--no-auto-config",
		"--schema", "file://" + mount + "/" + schemaFile, name,
	}}).Check(ctx)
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
