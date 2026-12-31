// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package directory adapts the declarations package to Dagger, so the
// engine's reading of what each generator and check declares reads Dagger's
// trees without importing Dagger itself: each function lists what Dagger
// finds in the workspace's artifacts, reads a Dagger Directory through
// tree/directory, and asks the declarations package.
//
// It imports the declaration package, whose init registers the Part
// constructors a module's declaration calls, so a process that reads the
// declarations through it has them.
//
// It rests on declaration, declarations, ownership, tree and tree/directory.
package directory

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"dagger.io/dagger/core"

	// The declaration package registers the Part constructors a module's
	// declaration calls, by its own import path, from its init.
	_ "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/declarations"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
)

// Code returns the patterns of the files each of the generators names is built
// from, by its name, as declarations.Code finds them in source.
func Code(
	ctx context.Context, source *core.Directory, names []string,
) (map[string][]string, error) {
	return declarations.Code(ctx, directory.Tree{Directory: source}, names)
}

// ClientCode is declarations.ClientCode of source.
func ClientCode(
	ctx context.Context, source *core.Directory, names []string,
) (map[string][]string, error) {
	return declarations.ClientCode(ctx, directory.Tree{Directory: source}, names)
}

// CheckCode is declarations.CheckCode of source.
func CheckCode(
	ctx context.Context, source *core.Directory, names []string,
) (map[string][]string, error) {
	return declarations.CheckCode(ctx, directory.Tree{Directory: source}, names)
}

// ModuleCode returns the patterns of the files each module of the workspace is
// built from, by its directory, as declarations.ModuleCode finds them in
// source.
func ModuleCode(ctx context.Context, source *core.Directory) (map[string][]string, error) {
	return declarations.ModuleCode(ctx, directory.Tree{Directory: source})
}

// Entrypoints returns the patterns of the code each module of source serves
// its functions through, as declarations.Entrypoints finds them.
func Entrypoints(ctx context.Context, source *core.Directory) ([]string, error) {
	return declarations.Entrypoints(ctx, directory.Tree{Directory: source})
}

// Generators returns what each generator Dagger finds in artifacts declares,
// by its name, <module>/<function>, as declarations.Generators reads it from
// source.
func Generators(
	ctx context.Context, source *core.Directory, artifacts *core.Artifacts,
) (ownership.Declarations, error) {
	if err := declarations.RefusedBuiltins(); err != nil {
		return nil, err
	}

	names, err := listed(ctx, artifacts, "generate")
	if err != nil {
		return nil, err
	}

	return declarations.Generators(ctx, directory.Tree{Directory: source}, Fetch, names)
}

// EachGenerator returns what declarations.EachGenerator does of each generator Dagger finds in
// artifacts.
// It fails when a module of the workspace fails to load, whose generators Dagger can't list.
func EachGenerator(
	ctx context.Context, source *core.Directory, artifacts *core.Artifacts,
) (ownership.Declarations, map[string]error, error) {
	if err := declarations.RefusedBuiltins(); err != nil {
		return nil, nil, err
	}

	names, err := listed(ctx, artifacts, "generate")
	if err != nil {
		return nil, nil, err
	}

	// Dagger lists a module that failed to load among the checks only.
	if _, err := listed(ctx, artifacts, "check"); err != nil {
		return nil, nil, err
	}

	return declarations.EachGenerator(ctx, directory.Tree{Directory: source}, Fetch, names)
}

// Checks returns what each check Dagger finds in artifacts declares it reads,
// by its name, <module>/<function>, as declarations.Checks reads it from
// source: the check Dagger adds for each generator in artifacts is not among
// them.
func Checks(
	ctx context.Context, source *core.Directory, artifacts *core.Artifacts,
) (ownership.Declarations, error) {
	checks, err := listed(ctx, artifacts, "check")
	if err != nil {
		return nil, err
	}

	generators, err := listed(ctx, artifacts, "generate")
	if err != nil {
		return nil, err
	}

	return declarations.Checks(ctx, directory.Tree{Directory: source}, Fetch, checks, generators)
}

// Fetch returns the source of the module from elsewhere at ref as Dagger
// fetches it, a declarations.Fetch: the context directory of its module
// source, the whole repository at the pinned commit, and the module's
// directory in it.
func Fetch(ctx context.Context, ref string) (tree.Tree, string, error) {
	src := core.NewModuleSource(ref)

	dir, err := src.SourceRootSubpath(ctx)
	if err != nil {
		return nil, "", err
	}

	return directory.Tree{Directory: src.ContextDirectory()}, dir, nil
}

// listed returns the names of the functions of artifacts with directive, such
// as generate, each as module/function, or an error naming a module that
// failed to load.
func listed(ctx context.Context, artifacts *core.Artifacts, directive string) ([]string, error) {
	items, err := artifacts.FilterDirectives([]string{directive}).Items(ctx)
	if err != nil {
		return nil, fmt.Errorf("list the functions marked +%s: %w", directive, err)
	}

	names := make([]string, 0, len(items))
	for _, item := range items {
		segments, err := item.Path(ctx)
		if err != nil {
			return nil, err
		}

		// Dagger lists a module that failed to load as a check of its own; its
		// load error, not the name, says what went wrong.
		loadError, err := item.LoadError(ctx)
		if err != nil {
			return nil, err
		}

		if loadError != "" {
			return nil, fmt.Errorf("module %s failed to load: %s", segments[0], loadError)
		}

		names = append(names, strings.Join(segments, "/"))
	}
	// Each item of a collection lists its function: the function is one name.
	slices.Sort(names)

	return slices.Compact(names), nil
}
