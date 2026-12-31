// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package toml

import (
	"context"
	"fmt"
	"maps"
	"path"
	"slices"

	"github.com/pelletier/go-toml/v2"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// ModuleDirs returns the directories of the workspace's own Dagger modules,
// sorted, as the dagger.toml of source lists them: a module elsewhere, such as
// one on github.com, is left out. A source with no dagger.toml has none.
// Dagger reads that file to find a module, so it is the one list; a Go module
// path or a file name says nothing Dagger does not.
func ModuleDirs(ctx context.Context, source tree.Tree) ([]string, error) {
	ok, err := source.Exists(ctx, model.Config)
	if err != nil {
		return nil, fmt.Errorf("find %s: %w", model.Config, err)
	}

	if !ok {
		return nil, nil
	}

	contents, err := source.Contents(ctx, model.Config)
	if err != nil {
		return nil, err
	}

	modules, err := Modules(contents)
	if err != nil {
		return nil, err
	}

	return slices.Sorted(maps.Values(modules)), nil
}

// moduleFile is the file that makes a directory a Dagger module.
const moduleFile = "dagger-module.toml"

// ModulesOfOthers returns the directories of the Dagger modules in source that another
// SDK than the one named sdk writes the code of, sorted: each whose dagger-module.toml
// names another runtime, and each that dagger.toml records as a module in a scope of
// another SDK. A module that states neither is left out, so that a new one can start
// from its name alone.
func ModulesOfOthers(ctx context.Context, source tree.Tree, sdk string) ([]string, error) {
	others, err := scopedModules(ctx, source, sdk)
	if err != nil {
		return nil, err
	}

	files, err := source.Glob(ctx, "**/"+moduleFile)
	if err != nil {
		return nil, fmt.Errorf("find modules: %w", err)
	}

	for _, file := range files {
		contents, err := source.Contents(ctx, file)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", file, err)
		}

		var module struct {
			Runtime struct {
				Source string `toml:"source"`
			} `toml:"runtime"`
		}
		// Lenient: Dagger owns the file's keys, and this reads only the one it needs.
		if err := toml.Unmarshal([]byte(contents), &module); err != nil {
			return nil, fmt.Errorf("parse %s: %w", file, err)
		}

		if runtime := module.Runtime.Source; runtime != "" && runtime != sdk {
			others = append(others, path.Dir(file))
		}
	}

	slices.Sort(others)

	return slices.Compact(others), nil
}

// scopedModules returns the directories that the dagger.toml of source, if it has one,
// records as modules in the scopes of every SDK but the one named sdk.
func scopedModules(ctx context.Context, source tree.Tree, sdk string) ([]string, error) {
	ok, err := source.Exists(ctx, model.Config)
	if err != nil {
		return nil, fmt.Errorf("find %s: %w", model.Config, err)
	}

	if !ok {
		return nil, nil
	}

	contents, err := source.Contents(ctx, model.Config)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", model.Config, err)
	}

	var config struct {
		SDKs map[string]struct {
			Scopes map[string]struct {
				IsModule bool `toml:"is-module"`
			} `toml:"scopes"`
		} `toml:"sdks"`
	}
	// Lenient: Dagger owns dagger.toml's keys, and this reads only the few it needs.
	if err := toml.Unmarshal([]byte(contents), &config); err != nil {
		return nil, fmt.Errorf("parse %s: %w", model.Config, err)
	}

	var dirs []string

	for name, recorded := range config.SDKs {
		for dir, scope := range recorded.Scopes {
			if name != sdk && scope.IsModule {
				dirs = append(dirs, path.Clean(dir))
			}
		}
	}

	return dirs, nil
}
