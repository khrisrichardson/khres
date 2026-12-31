// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package skip reads the functions a workspace's configuration skips: the
// check.skip, generate.skip and up.skip patterns of each module's entry in
// dagger.toml. Dagger removes what they match from every list of artifacts it
// returns, so this is how one reads them: a module's documentation lists its
// functions whatever a workspace skips, and a skip that names no function,
// which removes nothing, fails.
//
// Each pattern names one function of its module's main object, by name, not a
// glob, or a path below one, such as pins/stale, a generator's stale check: a
// glob could match functions of any kind, and a module's type definitions do
// not say which are checks, so only a name says exactly what a skip removes.
// Below a function, Dagger alone resolves the path. Dagger neither lists
// skipped artifacts nor reports a pattern that matches nothing
// (dagger/dagger#15629); Skipped is removed once it does both.
//
// It rests on dagger/toml and dagger/name.
package skip

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/name"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/dagger/toml"
)

// globCharacters are the characters a glob is written with, which a pattern
// that names a function by name holds none of.
const globCharacters = "*?[]{}!"

// A Function is a function of a workspace's module that the workspace's
// configuration skips for an action.
type Function struct {
	// Module is the module's name, and Name the function's, in GraphQL form,
	// as Dagger names each in an artifact's path, or the path below it the
	// skip names, its segments joined by slashes, as pins/stale.
	Module, Name string
	// Action is what the function is skipped for: check, generate or up.
	Action string
	// Description is the function's doc, as Dagger reads it.
	Description string
}

// Skipped returns the functions, and the paths below them, the
// configuration of ws skips, by module, then action, then name: of its own
// modules, and of those from elsewhere, at the source it gives. It fails with
// an *UnnamedError, naming each, when a pattern is a glob or names no function
// of its module's main object.
func Skipped(ctx context.Context, ws *core.Workspace) ([]Function, error) {
	contents, err := ws.ConfigRead(ctx, core.WorkspaceConfigReadOpts{Effective: true})
	if err != nil {
		return nil, fmt.Errorf("read the workspace's configuration: %w", err)
	}

	skips, err := toml.Skips(contents)
	if err != nil {
		return nil, err
	}

	dirs, err := toml.Modules(contents)
	if err != nil {
		return nil, err
	}

	elsewhere, err := toml.Elsewhere(contents)
	if err != nil {
		return nil, err
	}

	functions := map[string]map[string]string{}

	for _, s := range skips {
		if _, ok := functions[s.Module]; ok {
			continue
		}

		var source *core.ModuleSource
		if dir, ok := dirs[s.Module]; ok {
			source = ws.ModuleSource(dir)
		} else if ref, ok := elsewhere[s.Module]; ok {
			source = core.NewModuleSource(ref)
		} else {
			return nil, fmt.Errorf("dagger.toml: modules.%s skips functions of a module "+
				"that it gives no source for", s.Module)
		}

		described, err := mainFunctions(ctx, source, s.Module)
		if err != nil {
			return nil, err
		}

		functions[s.Module] = described
	}

	return resolve(skips, functions)
}

// An UnnamedError is the error Skipped returns when skips name no function of
// their module by name: a glob, or a name no main-object function has. The
// configuration is read, so it is what the configuration says, not a failure
// to read it.
type UnnamedError struct {
	// Skips are the skips that name no function, in the order read.
	Skips []toml.Skip
}

// Error names each skip that names no function, and what to do.
func (e *UnnamedError) Error() string {
	lines := make([]string, len(e.Skips))
	for i, s := range e.Skips {
		lines[i] = Unnamed(s)
	}

	return strings.Join(lines, "\n")
}

// Unnamed says that s names no function of its module by name, and what to do.
func Unnamed(s toml.Skip) string {
	return fmt.Sprintf("dagger.toml: modules.%s.%s.skip names %q, which names no function "+
		"of %s by name: name the function it means, or remove it",
		s.Module, s.Action, s.Pattern, s.Module)
}

// resolve returns the function, or the path below one, each of skips names,
// given functions, each module's main-object functions with their
// descriptions, by name; it fails, naming each, when a pattern is a glob or
// names no function. A path's segments are joined by slashes, as Dagger
// reads one written with colons.
func resolve(skips []toml.Skip, functions map[string]map[string]string) ([]Function, error) {
	var (
		out     []Function
		unnamed []toml.Skip
	)

	for _, s := range skips {
		skipped := strings.ReplaceAll(s.Pattern, ":", "/")
		function, _, _ := strings.Cut(skipped, "/")

		description, ok := functions[s.Module][function]
		if !ok || strings.ContainsAny(skipped, globCharacters) {
			unnamed = append(unnamed, s)

			continue
		}

		out = append(out, Function{
			Module: s.Module, Name: skipped, Action: s.Action, Description: description,
		})
	}

	if len(unnamed) > 0 {
		return nil, &UnnamedError{Skips: unnamed}
	}

	slices.SortFunc(out, func(a, b Function) int {
		return cmp.Or(
			strings.Compare(a.Module, b.Module),
			strings.Compare(a.Action, b.Action),
			strings.Compare(a.Name, b.Name),
		)
	})

	return slices.Compact(out), nil
}

// mainFunctions returns the functions of the main object of the module at
// source, with each one's description, by name, as its type definitions give
// them, which no skip filters. The workspace names it module, and it may name
// itself otherwise.
func mainFunctions(
	ctx context.Context, source *core.ModuleSource, module string,
) (map[string]string, error) {
	loaded := source.AsModule()

	objects, err := loaded.Objects(ctx)
	if err != nil {
		return nil, fmt.Errorf("read the functions of %s: %w", module, err)
	}

	own, err := loaded.Name(ctx)
	if err != nil {
		return nil, fmt.Errorf("read the name of %s: %w", module, err)
	}

	main := name.MainObject(own)

	for _, o := range objects {
		object, err := o.AsObject(ctx)
		if err != nil {
			return nil, err
		}

		objectName, err := object.Name(ctx)
		if err != nil {
			return nil, err
		}

		if objectName != main {
			continue
		}

		fns, err := object.Functions(ctx)
		if err != nil {
			return nil, err
		}

		described := make(map[string]string, len(fns))

		for _, f := range fns {
			fnName, err := f.Name(ctx)
			if err != nil {
				return nil, err
			}

			description, err := f.Description(ctx)
			if err != nil {
				return nil, err
			}

			described[fnName] = description
		}

		return described, nil
	}

	return nil, fmt.Errorf("%s declares no main object %s", module, main)
}
