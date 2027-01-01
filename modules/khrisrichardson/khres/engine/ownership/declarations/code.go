// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package declarations

import (
	"context"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2"

	daggertoml "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/dagger/toml"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// manifest is the file in a Dagger module's directory that names its
// entrypoint, and may list files outside it that its code is built from.
const manifest = "dagger-module.toml"

// Code returns the patterns of the files each of the generators names is built
// from, by its name: what the registered SDKs say a module is built from, in
// its module's directory, with the SDK code generated into it, its manifests,
// and what its manifest or its SDK says it is built from elsewhere. A change to any affects it as a
// change to what it reads does. An SDK's generator, which is Dagger's, is
// built from nothing here. A module from elsewhere is built from what its pin
// in dagger.toml names, so it is built from dagger.toml: a change to the pin
// is a change to it. So is a change to the DataFile that states what it reads and writes.
//
// It leaves out the modules a generator's own uses as clients, which
// ClientCode returns: generators run in an order in which each follows what it
// is built from, and through their clients some are built from each other.
func Code(ctx context.Context, source tree.Tree, names []string) (map[string][]string, error) {
	return codeOfNames(ctx, source, names, func(dir string, _ map[string][]string) []string {
		return []string{dir}
	})
}

// ClientCode returns the patterns of the files each module that the generators'
// own use as a client is built from, directly or through another, by the
// generator's name, as Code does for its own module: a change to any affects the
// generator, since their code does part of what it does, and the bindings
// generated for it may not change. A client from elsewhere is built from
// dagger.toml, which pins it.
func ClientCode(
	ctx context.Context, source tree.Tree, names []string,
) (map[string][]string, error) {
	return codeOfNames(ctx, source, names, func(dir string, clients map[string][]string) []string {
		return withClients(dir, clients)[1:]
	})
}

// CheckCode returns the patterns of the files each of the checks names is
// built from, by its name: what Code and ClientCode return for a generator,
// together, since checks run in no order.
func CheckCode(
	ctx context.Context, source tree.Tree, names []string,
) (map[string][]string, error) {
	return codeOfNames(ctx, source, names, withClients)
}

// codeOfNames returns the patterns of the code of each of names, by its name:
// that of each module used returns for its module's directory, given each
// module's clients.
func codeOfNames(
	ctx context.Context, source tree.Tree, names []string,
	used func(dir string, clients map[string][]string) []string,
) (map[string][]string, error) {
	config, err := readConfig(ctx, source)
	if err != nil {
		return nil, err
	}

	p, err := place(names, config, builtins)
	if err != nil {
		return nil, err
	}

	clients, err := daggertoml.Clients(config)
	if err != nil {
		return nil, err
	}

	given, err := data(ctx, source, model.DataFile)
	if err != nil {
		return nil, err
	}

	declares, err := dataOf(ctx, source, p.inSource, given)
	if err != nil {
		return nil, err
	}

	uses := map[string][]string{}

	var here []string

	for _, dir := range p.inSource {
		uses[dir] = used(dir, clients)
		here = append(here, slices.DeleteFunc(slices.Clone(uses[dir]), elsewhere)...)
	}

	byDir, err := codeOf(ctx, source, here)
	if err != nil {
		return nil, err
	}

	out := make(map[string][]string, len(p.inSource)+len(p.pinned))
	for name, dir := range p.inSource {
		for _, m := range uses[dir] {
			if elsewhere(m) {
				out[name] = append(out[name], model.Config)

				continue
			}

			out[name] = append(out[name], byDir[m]...)
		}

		if of, ok := declares[name]; ok {
			out[name] = append(out[name], tree.Exactly(of.file))
		}
	}

	for name := range p.pinned {
		out[name] = []string{model.Config}

		module, fn, _ := strings.Cut(name, "/")

		of, err := statedFor(given, module+"/", fn)
		if err != nil {
			return nil, err
		}

		if of != nil {
			out[name] = append(out[name], of.file)
		}
	}

	return out, nil
}

// elsewhere reports whether source names a module of another repository, not a
// directory of the workspace.
func elsewhere(source string) bool { return !daggertoml.Local(source) }

// withClients returns dir, a module's directory, and that of each module it
// uses as a client, directly or through another, once each: dir, then the
// others as they are met. clients gives each module's own, by its directory.
func withClients(dir string, clients map[string][]string) []string {
	out := []string{dir}
	for i := 0; i < len(out); i++ {
		for _, c := range clients[out[i]] {
			if !slices.Contains(out, c) {
				out = append(out, c)
			}
		}
	}

	return out
}

// ModuleCode returns the patterns of the files each module of the workspace is
// built from, by its directory, as Code does for a generator's module: what
// its SDK code is generated from.
func ModuleCode(ctx context.Context, source tree.Tree) (map[string][]string, error) {
	config, err := readConfig(ctx, source)
	if err != nil {
		return nil, err
	}

	dirs, err := daggertoml.Modules(config)
	if err != nil {
		return nil, err
	}

	return codeOf(ctx, source, slices.Collect(maps.Values(dirs)))
}

// codeOf returns the patterns of the code of the module in each of dirs, by
// its directory, as the registered SDKs say, with each stand-in among what
// they say found in source, and what they find outside the directory. A module of an SDK
// that none of them is has every file of its directory.
func codeOf(ctx context.Context, source tree.Tree, dirs []string) (map[string][]string, error) {
	if err := RefusedBuiltins(); err != nil {
		return nil, err
	}

	code := builtCode()

	found, err := discovery.Discover(ctx, source, code)
	if err != nil {
		return nil, err
	}

	unknown, err := unknownLanguage(ctx, source)
	if err != nil {
		return nil, err
	}

	out := map[string][]string{}
	for _, dir := range dirs {
		if _, ok := out[dir]; ok {
			continue
		}

		contents, err := source.Contents(ctx, path.Join(dir, manifest))
		if err != nil {
			return nil, fmt.Errorf("read %s of %s: %w", manifest, dir, err)
		}

		includes, err := Included(dir, contents)
		if err != nil {
			return nil, err
		}

		entry, err := entrypoint(dir, contents)
		if err != nil {
			return nil, err
		}

		beyond, err := outside(ctx, source, dir, entry)
		if err != nil {
			return nil, err
		}

		if slices.Contains(unknown, dir) {
			beyond = append(beyond, path.Join(tree.Exactly(dir), "**"))
		}

		out[dir] = modulePatterns(dir, code, found, slices.Concat(includes, beyond))
	}

	return out, nil
}

// unknownLanguage returns the directories of the modules of source that state an SDK, none of
// them registered: nothing says which of its files such a module is built from, so it is taken
// to be built from each.
func unknownLanguage(ctx context.Context, source tree.Tree) ([]string, error) {
	var out []string

	for i, sdk := range slices.Sorted(maps.Keys(builtins)) {
		others, err := daggertoml.ModulesOfOthers(ctx, source, sdk)
		if err != nil {
			return nil, err
		}

		if i == 0 {
			out = others

			continue
		}

		out = slices.DeleteFunc(out, func(dir string) bool { return !slices.Contains(others, dir) })
	}

	return out, nil
}

// modulePatterns returns the patterns of a module's code: each of code, the
// patterns of what a module is built from, in dir, and the manifests of dir;
// then the files found in dir for each stand-in among code, as Discover
// returns them; and outside, those of the files outside dir it is built from.
func modulePatterns(
	dir string, code []string, found map[string][]string, outside []string,
) []string {
	var own, standing []string

	in := tree.Exactly(dir)

	for _, p := range code {
		patterns, ok := found[p]
		if !ok {
			own = append(own, path.Join(in, p))

			continue
		}

		for _, f := range patterns {
			if strings.HasPrefix(f, in+"/") {
				standing = append(standing, f)
			}
		}
	}

	return slices.Concat(own, []string{path.Join(in, "**", manifest)}, standing, outside)
}

// Entrypoints returns the patterns of the code each module of source serves
// its functions through: the entrypoint its manifest names, which the SDK
// generates from the module's code. Its generators and checks are declared
// there, so a change to one changes them, though only generated files change.
func Entrypoints(ctx context.Context, source tree.Tree) ([]string, error) {
	manifests, err := source.Matching(ctx, []string{"**/" + manifest})
	if err != nil {
		return nil, fmt.Errorf("find each %s: %w", manifest, err)
	}

	var out []string

	for _, file := range manifests {
		contents, err := source.Contents(ctx, file)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", file, err)
		}

		p, err := entrypoint(path.Dir(file), contents)
		if err != nil {
			return nil, err
		}

		if p != "" {
			out = append(out, path.Join(tree.Exactly(p), "**"))
		}
	}

	return out, nil
}

// entrypoint returns the directory of the entrypoint the manifest contents, in
// dir, names, relative to the workspace's root, or "" for none.
func entrypoint(dir, contents string) (string, error) {
	var m struct {
		Entrypoint struct {
			Source string `toml:"source"`
		} `toml:"entrypoint"`
	}
	// Lenient: Dagger owns dagger-module.toml's keys, and this reads only the ones it needs.
	if err := toml.Unmarshal([]byte(contents), &m); err != nil {
		return "", fmt.Errorf("parse %s: %w", path.Join(dir, manifest), err)
	}

	if m.Entrypoint.Source == "" {
		return "", nil
	}

	return path.Join(dir, m.Entrypoint.Source), nil
}

// Included returns the patterns the manifest contents, in dir, includes,
// relative to the workspace's root. An excluding pattern, with a leading !,
// is left out, so what a module is built from is never less than its code.
func Included(dir, contents string) ([]string, error) {
	var m struct {
		Include []string `toml:"include"`
	}
	// Lenient: Dagger owns dagger-module.toml's keys, and this reads only the ones it needs.
	if err := toml.Unmarshal([]byte(contents), &m); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path.Join(dir, manifest), err)
	}

	var out []string

	for _, p := range m.Include {
		if strings.HasPrefix(p, "!") {
			continue
		}

		joined := path.Join(tree.Exactly(dir), p)
		if joined == ".." || strings.HasPrefix(joined, "../") {
			return nil, fmt.Errorf("%s includes %s, outside the workspace",
				path.Join(dir, manifest), p)
		}

		out = append(out, joined)
	}

	return out, nil
}
