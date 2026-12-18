// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package declarations finds what each generator of the workspace declares it
// reads and writes: the declaration.Files each module's source declares, and,
// for the generator of an SDK, which is Dagger's and so has no source to
// declare it, what RegisterBuiltin registers for the SDK. It finds too what
// each module is built from, as the SDKs RegisterBuiltin registers say.
//
// It calls a Part constructor a declaration names by the registration the
// declaration package holds, takes an SDK from its own registry, and finds
// each stand-in an SDK's code names through the discovery package's, so it
// rests on no package that owns a kind of part, a stand-in or an SDK's
// language: a process that reads declarations imports each such package,
// which registers its own.
package declarations

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"dagger.io/dagger/core"

	daggertoml "github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/toml"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration/model"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/ownership"
)

// sdkGenerator is the name of an SDK module's generator.
const sdkGenerator = "generate"

// staleCheck is the last segment of the name of the check Dagger adds for
// each generator, which fails when the generator would change anything.
const staleCheck = "stale"

// Generators returns what each generator Dagger finds in artifacts declares,
// by its name, <module>/<function>: each module's from its source, and each
// SDK's, as RegisterBuiltin registers it. dagger.toml in source records where
// each module is, and which is each SDK's.
func Generators(
	ctx context.Context, source *core.Directory, artifacts *core.Artifacts,
) (ownership.Declarations, error) {
	if err := RefusedBuiltins(); err != nil {
		return nil, err
	}

	names, err := listed(ctx, artifacts, "generate")
	if err != nil {
		return nil, err
	}

	config, err := source.File(declaration.Config).Contents(ctx)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", declaration.Config, err)
	}

	inSource, builtin, err := place(names, config, builtins)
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

	config, err := source.File(declaration.Config).Contents(ctx)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", declaration.Config, err)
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
			out[name] = model.Files{}
		}
	}

	return out, nil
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

// place returns, of the generators names, those a module of the workspace
// holds, each with its module's directory, and those of an SDK, with what
// registered declares for the SDK's generator, as the dagger.toml text config
// records them. Any other is one nothing declares for.
func place(
	names []string, config string, registered map[string]SDK,
) (map[string]string, ownership.Declarations, error) {
	dirs, err := daggertoml.Modules(config)
	if err != nil {
		return nil, nil, err
	}

	sdks, err := daggertoml.SDKModules(config)
	if err != nil {
		return nil, nil, err
	}

	sdkOf := make(map[string]string, len(sdks))
	for sdk, module := range sdks {
		sdkOf[module] = sdk
	}

	inSource, builtin := map[string]string{}, ownership.Declarations{}

	for _, name := range names {
		module, fn, _ := strings.Cut(name, "/")
		sdk, isSDK := sdkOf[module]

		switch {
		case dirs[module] != "":
			inSource[name] = dirs[module]
		case isSDK && fn == sdkGenerator:
			r, ok := registered[sdk]
			if !ok {
				return nil, nil, fmt.Errorf("%s is the generator of the %s SDK, whose "+
					"declaration no package this module imports registers; import the "+
					"package that owns the %s SDK's language", name, sdk, sdk)
			}

			builtin[name] = model.Files(r.Generator)
		default:
			return nil, nil, fmt.Errorf("%s is the generator of a module from elsewhere, "+
				"which declares nothing it reads or writes", name)
		}
	}

	return inSource, builtin, nil
}

// complete returns found with builtin added, failing unless every generator
// of names declares what it writes, and every output it declares is one a
// declaration may hold, as Output.Validate says.
func complete(
	found, builtin ownership.Declarations, names []string,
) (ownership.Declarations, error) {
	maps.Copy(found, builtin)

	var invalid []error

	for _, name := range slices.Sorted(maps.Keys(found)) {
		for i := range found[name].Outputs {
			if err := found[name].Outputs[i].Validate(); err != nil {
				invalid = append(invalid, fmt.Errorf("%s: %w", name, err))
			}
		}
	}

	if err := errors.Join(invalid...); err != nil {
		return nil, err
	}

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
