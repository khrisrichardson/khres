// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package declarations finds what each generator of the workspace declares it
// reads and writes: the Files each module's source declares, and, for the
// generator of an SDK, which is Dagger's and so has no source to declare it,
// what RegisterBuiltin registers for the SDK. It finds too what each module is
// built from, as the SDKs RegisterBuiltin registers say. It reads the
// workspace through a tree.Tree, with no Dagger in it; its directory package
// reads a Dagger Directory, and the functions Dagger lists, through it.
//
// It calls a Part constructor a declaration names by the registration the
// declaration model holds, takes an SDK from its own registry, and finds each
// stand-in an SDK's code names through the discovery package's, so it rests
// on no package that owns a kind of part, a stand-in or an SDK's language: a
// process that reads declarations imports each such package, which registers
// its own, the declaration package that a module declares its files through
// among them.
package declarations

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	daggertoml "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/dagger/toml"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// sdkGenerator is the name of an SDK module's generator.
const sdkGenerator = "generate"

// staleCheck is the last segment of the name of the check Dagger adds for
// each generator, which fails when the generator would change anything.
const staleCheck = "stale"

// Generators returns what each of names, the generators Dagger finds, each as
// <module>/<function>, declares, by its name: each module's from its source,
// and each SDK's, as RegisterBuiltin registers it. dagger.toml in source
// records where each module is, and which is each SDK's. A module from
// elsewhere declares in its own source, which fetch returns, what its
// generators read and write. Their patterns name files of source, as a local
// module's do. An output in the module itself is that repository's to write, so
// it is left out, unless source holds the module too.
func Generators(
	ctx context.Context, source tree.Tree, fetch Fetch, names []string,
) (ownership.Declarations, error) {
	if err := RefusedBuiltins(); err != nil {
		return nil, err
	}

	config, err := readConfig(ctx, source)
	if err != nil {
		return nil, err
	}

	p, err := place(names, config, builtins)
	if err != nil {
		return nil, err
	}

	out, err := functions(ctx, source, p.inSource)
	if err != nil {
		return nil, err
	}

	fetched, err := fetchedFunctions(ctx, source, fetch, p.pinned, functions)
	if err != nil {
		return nil, err
	}

	maps.Copy(inDirs(out, p.inSource), fetched)

	return complete(out, p.builtin, names)
}

// Checks returns what each of checks, the checks Dagger finds, each as
// <module>/<function>, declares it reads, by its name, from its module's source. A check
// that takes no workspace reads none of it, and declares nothing: what it is built from
// is all that it reads. One that declares nothing and does not show that it takes none,
// as one of a module written in another language, reads every file and the Git history,
// so every change affects it. The check Dagger adds for each of generators, its name the
// generator's and stale, is not among them: a reconcile asks the same of every generator
// at once. dagger.toml in source records where each module is. A module from elsewhere
// declares its checks in its own source, which fetch returns; their patterns name files
// of source, as a local module's do.
func Checks(
	ctx context.Context, source tree.Tree, fetch Fetch, checks, generators []string,
) (ownership.Declarations, error) {
	names := slices.DeleteFunc(slices.Clone(checks), func(name string) bool {
		generator, ok := strings.CutSuffix(name, "/"+staleCheck)

		return ok && slices.Contains(generators, generator)
	})

	config, err := readConfig(ctx, source)
	if err != nil {
		return nil, err
	}

	dirs, err := daggertoml.Modules(config)
	if err != nil {
		return nil, err
	}

	elsewhere, err := daggertoml.Elsewhere(config)
	if err != nil {
		return nil, err
	}

	inSource, pinned := map[string]string{}, map[string]string{}

	for _, name := range names {
		module, _, _ := strings.Cut(name, "/")

		switch {
		case dirs[module] != "":
			inSource[name] = dirs[module]
		case elsewhere[module] != "":
			pinned[name] = elsewhere[module]
		default:
			return nil, fmt.Errorf("%s is the check of a module dagger.toml does not "+
				"record, which declares nothing it reads", name)
		}
	}

	out, err := checkFunctions(ctx, source, inSource)
	if err != nil {
		return nil, err
	}

	fetched, err := fetchedFunctions(ctx, source, fetch, pinned, checkFunctions)
	if err != nil {
		return nil, err
	}

	maps.Copy(inDirs(out, inSource), fetched)

	return out, nil
}

// inDirs returns out, what functions of the workspace's own modules declare, each with its
// outputs in its module joined to the module's directory, which functions holds by its name.
func inDirs(out ownership.Declarations, functions map[string]string) ownership.Declarations {
	for name, files := range out {
		out[name] = files.InDir(functions[name])
	}

	return out
}

// checkFunctions returns what each of functions, which are checks, declares or is taken
// to read, as Checks says.
func checkFunctions(
	ctx context.Context, source tree.Tree, functions map[string]string,
) (ownership.Declarations, error) {
	e, err := evaluatorOf(ctx, source)
	if err != nil {
		return nil, err
	}

	out, err := e.declared(functions)
	if err != nil {
		return nil, err
	}

	others, err := e.undeclared(functions, out)
	if err != nil {
		return nil, err
	}

	maps.Copy(out, others)

	return out, nil
}

// Fetch returns the source of the module from elsewhere at ref, as dagger.toml
// records it, as the tree it is fetched in, and the directory of that tree
// that holds the module.
type Fetch func(ctx context.Context, ref string) (tree.Tree, string, error)

// fetchedFunctions returns what each of pinned, functions of modules from
// elsewhere by their name, each with its module's ref, declares, as of returns it from the
// module's source as fetch returns that. Its outputs in its module are placed in source when
// that holds the module, as a generator of one writes its own files only there, and left out
// when it doesn't.
func fetchedFunctions(
	ctx context.Context, source tree.Tree, fetch Fetch, pinned map[string]string,
	of func(context.Context, tree.Tree, map[string]string) (ownership.Declarations, error),
) (ownership.Declarations, error) {
	byRef := map[string]map[string]string{}
	for name, ref := range pinned {
		if byRef[ref] == nil {
			byRef[ref] = map[string]string{}
		}

		byRef[ref][name] = ""
	}

	out := ownership.Declarations{}

	for _, ref := range slices.Sorted(maps.Keys(byRef)) {
		own, dir, err := fetch(ctx, ref)
		if err != nil {
			return nil, fmt.Errorf("fetch %s: %w", ref, err)
		}

		for name := range byRef[ref] {
			byRef[ref][name] = dir
		}

		found, err := of(ctx, own, byRef[ref])
		if err != nil {
			return nil, fmt.Errorf("%s: %w", ref, err)
		}

		held, err := holds(ctx, source, dir)
		if err != nil {
			return nil, err
		}

		for name, files := range found {
			if held {
				out[name] = files.InDir(dir)
			} else {
				out[name] = files.OutOfModule()
			}
		}
	}

	return out, nil
}

// holds reports whether source has a Dagger module in dir.
func holds(ctx context.Context, source tree.Tree, dir string) (bool, error) {
	for _, manifest := range model.Manifests {
		found, err := source.Glob(ctx, path.Join(dir, manifest))
		if err != nil {
			return false, fmt.Errorf("look for a module in %s: %w", dir, err)
		}

		if len(found) > 0 {
			return true, nil
		}
	}

	return false, nil
}

// readConfig returns the text of source's dagger.toml.
func readConfig(ctx context.Context, source tree.Tree) (string, error) {
	config, err := source.Contents(ctx, model.Config)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", model.Config, err)
	}

	return config, nil
}

// placed is where place finds each of the generators it is given.
type placed struct {
	// inSource holds those a module of the workspace holds, each with its
	// module's directory.
	inSource map[string]string
	// builtin holds those of an SDK, with what is registered for the SDK's
	// generator.
	builtin ownership.Declarations
	// pinned holds those of a module from elsewhere, each with its module's
	// ref.
	pinned map[string]string
}

// place returns where each of the generators names is, as the dagger.toml
// text config records it, with what registered declares for an SDK's
// generator. Any other is one nothing declares for.
func place(names []string, config string, registered map[string]SDK) (placed, error) {
	dirs, err := daggertoml.Modules(config)
	if err != nil {
		return placed{}, err
	}

	sdks, err := daggertoml.SDKModules(config)
	if err != nil {
		return placed{}, err
	}

	elsewhere, err := daggertoml.Elsewhere(config)
	if err != nil {
		return placed{}, err
	}

	sdkOf := make(map[string]string, len(sdks))
	for sdk, module := range sdks {
		sdkOf[module] = sdk
	}

	p := placed{
		inSource: map[string]string{}, builtin: ownership.Declarations{}, pinned: map[string]string{},
	}

	for _, name := range names {
		module, fn, _ := strings.Cut(name, "/")
		sdk, isSDK := sdkOf[module]

		switch {
		case dirs[module] != "":
			p.inSource[name] = dirs[module]
		case isSDK && fn == sdkGenerator:
			r, ok := registered[sdk]
			if !ok {
				return placed{}, fmt.Errorf("%s is the generator of the %s SDK, whose "+
					"declaration no package this module imports registers; import the "+
					"package that owns the %s SDK's language", name, sdk, sdk)
			}

			p.builtin[name] = r.Generator
		case !isSDK && elsewhere[module] != "":
			p.pinned[name] = elsewhere[module]
		default:
			return placed{}, fmt.Errorf("%s is a generator of a module that "+
				"declares nothing it reads or writes", name)
		}
	}

	return p, nil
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
