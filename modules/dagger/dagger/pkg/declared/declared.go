// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package declared finds what each generator of the workspace declares it
// reads and writes: the workspace.Files each module's source declares, and,
// for the generator of the Go SDK, which is Dagger's, GoSDK.
//
// It is its own package, apart from workspace, since it reads dagger.toml,
// which the dagger/toml package reads with the workspace package. It calls a
// Part constructor a declaration names by the registration the workspace
// package holds, so it rests on no package that owns a kind of part: a process
// that reads declarations imports each such package, which registers its own.
package declared

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"dagger.io/dagger/core"

	daggertoml "github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/toml"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/ownership"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/workspace"
)

// GoSDK is what the generator of Dagger's Go SDK, generate, reads and writes:
// it reads each Go module and the dagger.toml that records the Dagger modules
// among them, writes each Dagger module's SDK code and manifest whole, and
// tidies its go.mod and go.sum.
var GoSDK = workspace.Files{
	Inputs:        slices.Concat(workspace.ModuleFiles, workspace.GoModFiles),
	DaggerModules: true,
	Outputs: []workspace.Output{{
		Kind: workspace.Exclusive,
		Paths: []string{
			"**/dagger-module.toml", "**/dagger.gen.go", "**/dagger.dispatch.gen.go",
			"**/.dagger-generated.json", "**/internal/dagger/**",
		},
	}, {
		Kind: workspace.Shared, Paths: workspace.GoModFiles, Part: workspace.Tidy(),
	}},
}

// sdkGenerator is the name of an SDK module's generator.
const sdkGenerator = "generate"

// staleCheck is the last segment of the name of the check Dagger adds for
// each generator, which fails when the generator would change anything.
const staleCheck = "stale"

// Generators returns what each generator Dagger finds in artifacts declares,
// by its name, <module>/<function>: each module's from its source, and the
// Go SDK's, GoSDK. dagger.toml in source records where each module is, and
// which is the Go SDK's.
func Generators(
	ctx context.Context, source *core.Directory, artifacts *core.Artifacts,
) (ownership.Declarations, error) {
	names, err := listed(ctx, artifacts, "generate")
	if err != nil {
		return nil, err
	}

	config, err := source.File(workspace.Config).Contents(ctx)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", workspace.Config, err)
	}

	inSource, builtin, err := place(names, config)
	if err != nil {
		return nil, err
	}

	out, err := functions(ctx, source, inSource)
	if err != nil {
		return nil, err
	}

	return complete(out, builtin, names)
}

// Checks returns what each check Dagger finds in artifacts declares it reads,
// by its name, <module>/<function>, from its module's source. A check
// that takes no workspace reads none of it, and declares nothing: what it is
// built from is all that it reads. The check Dagger adds for each generator,
// its name the generator's and stale, is not among them: a reconcile asks
// the same of every generator at once. dagger.toml in source records where
// each module is.
func Checks(
	ctx context.Context, source *core.Directory, artifacts *core.Artifacts,
) (ownership.Declarations, error) {
	all, err := listed(ctx, artifacts, "check")
	if err != nil {
		return nil, err
	}

	generators, err := listed(ctx, artifacts, "generate")
	if err != nil {
		return nil, err
	}

	names := slices.DeleteFunc(all, func(name string) bool {
		generator, ok := strings.CutSuffix(name, "/"+staleCheck)

		return ok && slices.Contains(generators, generator)
	})

	config, err := source.File(workspace.Config).Contents(ctx)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", workspace.Config, err)
	}

	dirs, err := daggertoml.Modules(config)
	if err != nil {
		return nil, err
	}

	inSource := map[string]string{}

	for _, name := range names {
		module, _, _ := strings.Cut(name, "/")
		if dirs[module] == "" {
			return nil, fmt.Errorf("%s is the check of a module from elsewhere, "+
				"which declares nothing it reads", name)
		}

		inSource[name] = dirs[module]
	}

	out, err := functions(ctx, source, inSource)
	if err != nil {
		return nil, err
	}

	for name := range inSource {
		if _, ok := out[name]; !ok {
			out[name] = workspace.Files{}
		}
	}

	return out, nil
}

// listed returns the names of the functions of artifacts with directive, such
// as generate, each as module/function.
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

		names = append(names, strings.Join(segments, "/"))
	}
	// Each item of a collection lists its function: the function is one name.
	slices.Sort(names)

	return slices.Compact(names), nil
}

// place returns, of the generators names, those a module of the workspace
// holds, each with its module's directory, and those of an SDK, with what
// each declares, as the dagger.toml text config records them. Any other is
// one nothing declares for.
func place(names []string, config string) (map[string]string, ownership.Declarations, error) {
	dirs, err := daggertoml.Modules(config)
	if err != nil {
		return nil, nil, err
	}

	sdks, err := daggertoml.SDKModules(config)
	if err != nil {
		return nil, nil, err
	}

	inSource, builtin := map[string]string{}, ownership.Declarations{}

	for _, name := range names {
		module, fn, _ := strings.Cut(name, "/")
		switch {
		case dirs[module] != "":
			inSource[name] = dirs[module]
		case module == sdks["go"] && fn == sdkGenerator:
			builtin[name] = GoSDK
		default:
			return nil, nil, fmt.Errorf("%s is the generator of a module from elsewhere, "+
				"which declares nothing it reads or writes", name)
		}
	}

	return inSource, builtin, nil
}

// complete returns found with builtin added, failing unless every generator
// of names declares what it writes.
func complete(
	found, builtin ownership.Declarations, names []string,
) (ownership.Declarations, error) {
	maps.Copy(found, builtin)

	var undeclared []string

	for _, name := range names {
		if _, ok := found[name]; !ok {
			undeclared = append(undeclared, name)
		}
	}

	if len(undeclared) > 0 {
		slices.Sort(undeclared)

		return nil, fmt.Errorf("these generators declare no Files: %s",
			strings.Join(undeclared, ", "))
	}

	return found, nil
}
