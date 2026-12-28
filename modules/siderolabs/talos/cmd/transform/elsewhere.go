// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"fmt"

	daggertoml "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/dagger/toml"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/kustomization"
	"github.com/khrisrichardson/khres/modules/siderolabs/talos/pkg/fleet"

	"dagger/talos-transform/internal/dagger"
)

// settingKeys is the setting's dotted key in dagger.toml, whatever the workspace
// names the module: settingKey of each.
const settingKeys = "modules.*.settings.builtElsewhere"

// builtElsewhereFiles is what BuiltElsewhere reads, the workspace's YAML, the
// fleets among it, and dagger.toml, and writes: kustomize-validate's setting
// there.
var builtElsewhereFiles = declaration.Files{
	Inputs: declaration.YAMLFiles,
	Outputs: []declaration.Output{{
		Kind: declaration.Shared, Paths: []string{declaration.Config},
		Part: declaration.TOMLKeys(settingKeys),
	}},
}

// settingKey returns the dotted key in dagger.toml of the setting that names
// what kustomize-validate leaves to another tool, for the module named module.
func settingKey(module string) string {
	return "modules." + module + ".settings." + kustomization.BuiltElsewhereSetting
}

// BuiltElsewhere writes the Talos fleets' directories into kustomize-validate's setting.
//
// A fleet's documents are Talos's, not Kubernetes resources, so kustomize
// alone cannot build its nodes, and kustomize-validate leaves out what its
// builtElsewhere setting in dagger.toml names. BuiltElsewhere writes the whole
// list: each fleet's root, or, for a fleet at the workspace's root, its nodes'
// directories. It removes the setting when there is no fleet. It writes to
// each kustomize-validate dagger.toml records, told by its source, whatever
// the workspace names it, and writes nothing where there is none, or to one
// pinned to a version from before the setting. Its stale check fails when a
// fleet is added, moved or removed and the setting is not.
// +generate
func (*TalosTransform) BuiltElsewhere(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, builtElsewhereFiles, &cs, &err)

	src, err := directory.Resolved(ctx, ws, builtElsewhereFiles)
	if err != nil {
		return nil, err
	}

	contents, err := src.File(declaration.Config).Contents(ctx)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", declaration.Config, err)
	}

	modules, err := kustomization.ValidateModules(contents)
	if err != nil {
		return nil, err
	}

	if len(modules) == 0 {
		return src.Changes(src), nil
	}

	all, err := fleets(ctx, src)
	if err != nil {
		return nil, err
	}

	directories := fleet.BuiltElsewhere(all)

	value, err := json.Marshal(directories)
	if err != nil {
		return nil, fmt.Errorf("encode the directories: %w", err)
	}

	edited := builtElsewhereFiles.Workspace(ws)

	for _, m := range modules {
		if len(directories) == 0 {
			// Dagger refuses to remove a key that is not set.
			if isSet(contents, m) {
				edited = edited.WithoutConfigValue(settingKey(m))
			}

			continue
		}

		set := edited.WithConfigValue(settingKey(m), string(value))

		written, err := set.File(declaration.Config).Contents(ctx)
		if err != nil {
			return nil, fmt.Errorf("set %s: %w", settingKey(m), err)
		}

		if takesList(written, m) {
			edited = set
		}
	}

	return src.WithFile(declaration.Config, edited.File(declaration.Config)).Changes(src), nil
}

// isSet reports whether dagger.toml, whose contents are given, sets module's
// setting, to a list, an empty one too, or to anything else.
func isSet(contents, module string) bool {
	list, err := daggertoml.ListSetting(contents, module, kustomization.BuiltElsewhereSetting)

	return list != nil || err != nil
}

// takesList reports whether module has the setting, given dagger.toml's
// contents once Dagger has set it: Dagger writes a value by the type of the
// module's own argument, and as one string for a module with no such argument,
// one pinned to a version from before it.
func takesList(contents, module string) bool {
	_, err := daggertoml.ListSetting(contents, module, kustomization.BuiltElsewhereSetting)

	return err == nil
}
