// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/daggertoml"
	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/workspace"

	"dagger/transform/internal/dagger"
)

// checksFile lists the workspace's own modules that hold a check or a
// generator.
const checksFile = ".github/checks.json"

// Checks writes .github/checks.json.
//
// The file lists, as a JSON array of names in order, the workspace's own
// modules that declare a check or a generator.
//
// dagger check <module> runs one module's checks and its generators' stale
// checks, loading that module alone, so a workflow can run each in a job of
// its own. Dagger finds the functions, as it does for dagger check, so no list
// is kept by hand; a module from elsewhere, such as go-sdk, is not listed. Its
// stale check fails when a module gains or loses its checks and the file does
// not.
// +generate
func (*Transform) Checks(ctx context.Context, ws *dagger.Workspace) (*dagger.Changeset, error) {
	source := workspace.Sources(ws)
	config, err := source.File("dagger.toml").Contents(ctx)
	if err != nil {
		return nil, fmt.Errorf("read dagger.toml: %w", err)
	}
	own, err := daggertoml.Modules(config)
	if err != nil {
		return nil, err
	}
	names := map[string]bool{}
	for _, directive := range []string{checkDirective, generateDirective} {
		found, entriesErr := entries(ctx, ws, directive)
		if entriesErr != nil {
			return nil, entriesErr
		}
		for _, e := range found {
			module, _, _ := strings.Cut(e.name, "/")
			if _, ok := own[module]; ok {
				names[module] = true
			}
		}
	}
	list, err := json.Marshal(slices.Sorted(maps.Keys(names)))
	if err != nil {
		return nil, err
	}
	return source.WithNewFile(checksFile, string(list)+"\n").Changes(source), nil
}
