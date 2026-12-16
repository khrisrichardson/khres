// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package declared

import (
	"context"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"dagger.io/dagger/core"

	daggertoml "github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/dagger/toml"
	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/workspace"
)

// manifest is the file in a Dagger module's directory that lists the files
// outside it that its code is built from.
const manifest = "dagger-module.toml"

// Code returns the patterns of the files each of the generators names is built
// from, by its name: the Go source and manifests of its module's directory,
// with the SDK code generated into it, the files of embedded, the patterns
// workspace.Embedded returns, that its Go embeds, and what its manifest
// includes from elsewhere. A change to any wakes it as a change to what it
// reads does. The Go SDK's generator, which is Dagger's, is built from nothing
// here.
func Code(
	ctx context.Context, source *core.Directory, names, embedded []string,
) (map[string][]string, error) {
	config, err := source.File(workspace.Config).Contents(ctx)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", workspace.Config, err)
	}

	inSource, _, err := place(names, config)
	if err != nil {
		return nil, err
	}

	byDir, err := codeOf(ctx, source, slices.Collect(maps.Values(inSource)), embedded)
	if err != nil {
		return nil, err
	}

	out := make(map[string][]string, len(inSource))
	for name, dir := range inSource {
		out[name] = byDir[dir]
	}

	return out, nil
}

// ModuleCode returns the patterns of the files each module of the workspace is
// built from, by its directory, as Code does for a generator's module: what
// its SDK code is generated from.
func ModuleCode(
	ctx context.Context, source *core.Directory, embedded []string,
) (map[string][]string, error) {
	config, err := source.File(workspace.Config).Contents(ctx)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", workspace.Config, err)
	}

	dirs, err := daggertoml.Modules(config)
	if err != nil {
		return nil, err
	}

	return codeOf(ctx, source, slices.Collect(maps.Values(dirs)), embedded)
}

// codeOf returns the patterns of the code of the module in each of dirs, by
// its directory.
func codeOf(
	ctx context.Context, source *core.Directory, dirs, embedded []string,
) (map[string][]string, error) {
	out := map[string][]string{}
	for _, dir := range dirs {
		if _, ok := out[dir]; ok {
			continue
		}

		contents, err := source.File(path.Join(dir, manifest)).Contents(ctx)
		if err != nil {
			return nil, fmt.Errorf("read %s of %s: %w", manifest, dir, err)
		}

		includes, err := Included(dir, contents)
		if err != nil {
			return nil, err
		}

		out[dir] = modulePatterns(dir, includes, embedded)
	}

	return out, nil
}

// modulePatterns returns the patterns of a module's code: the Go source and
// manifests of dir, the files of embedded in it, and the files its manifest
// includes.
func modulePatterns(dir string, includes, embedded []string) []string {
	own := []string{workspace.GoSources, workspace.GoMods, workspace.GoSums, "**/" + manifest}

	out := make([]string, 0, len(own)+len(includes))
	for _, p := range own {
		out = append(out, path.Join(dir, p))
	}

	for _, p := range embedded {
		if strings.HasPrefix(p, dir+"/") {
			out = append(out, p)
		}
	}

	return append(out, includes...)
}

// Entrypoints returns the patterns of the code each module of source serves
// its functions through: the entrypoint its manifest names, which the SDK
// generates from the module's code. Its generators and checks are declared
// there, so a change to one changes them, though only generated files change.
func Entrypoints(ctx context.Context, source *core.Directory) ([]string, error) {
	manifests, err := workspace.Matching(ctx, source, []string{"**/" + manifest})
	if err != nil {
		return nil, err
	}

	var out []string

	for _, file := range manifests {
		contents, err := source.File(file).Contents(ctx)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", file, err)
		}

		p, err := entrypoint(path.Dir(file), contents)
		if err != nil {
			return nil, err
		}

		if p != "" {
			out = append(out, p)
		}
	}

	return out, nil
}

// entrypoint returns the pattern of the entrypoint the manifest contents, in
// dir, names, relative to the workspace's root, or "" for none.
func entrypoint(dir, contents string) (string, error) {
	var m struct {
		Entrypoint struct {
			Source string `toml:"source"`
		} `toml:"entrypoint"`
	}
	if err := toml.Unmarshal([]byte(contents), &m); err != nil {
		return "", fmt.Errorf("parse %s: %w", path.Join(dir, manifest), err)
	}

	if m.Entrypoint.Source == "" {
		return "", nil
	}

	return path.Join(dir, m.Entrypoint.Source, "**"), nil
}

// Included returns the patterns the manifest contents, in dir, includes,
// relative to the workspace's root. An excluding pattern, with a leading !,
// is left out, so what a module is built from is never less than its code.
func Included(dir, contents string) ([]string, error) {
	var m struct {
		Include []string `toml:"include"`
	}
	if err := toml.Unmarshal([]byte(contents), &m); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path.Join(dir, manifest), err)
	}

	var out []string

	for _, p := range m.Include {
		if strings.HasPrefix(p, "!") {
			continue
		}

		joined := path.Join(dir, p)
		if joined == ".." || strings.HasPrefix(joined, "../") {
			return nil, fmt.Errorf("%s includes %s, outside the workspace",
				path.Join(dir, manifest), p)
		}

		out = append(out, joined)
	}

	return out, nil
}
