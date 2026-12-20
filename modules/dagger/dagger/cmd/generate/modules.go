// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"go/parser"
	"go/token"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/mod/modfile"

	record "github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/cli"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"
	attributesdirectory "github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/git/attributes/directory"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/ownership/hold"
	gomodule "github.com/khrisrichardson/khres/modules/golang/go/pkg/module"

	"dagger/dagger-generate/internal/dagger"
)

// unpublished is the version a go.mod requires a workspace module at, which a
// replace by its directory then stands for.
const unpublished = "v0.0.0-00010101000000-000000000000"

// modulesFiles is what Modules reads, the Go packages, .gitattributes, which
// says which Go is generated, each module's dagger-module.toml and the
// tool.yaml of a module Tools writes, and writes: the go.mod and
// go.sum a hand-written module starts from, which others own once written.
var modulesFiles = declaration.Files{
	Inputs: slices.Concat(gomodule.PackageFiles,
		[]string{declaration.Attributes, "**/" + moduleFile, "**/" + record.File}),
	Outputs: []declaration.Output{{
		Kind: declaration.Shared, Beside: "**/" + moduleFile,
		Paths: []string{goModFile, "go.sum"}, Part: declaration.Seed(),
	}},
}

// Modules writes the go.mod and go.sum of each hand-written module that has none.
//
// A module is a directory with a dagger-module.toml. The SDK writes no go.mod
// for a module inside another Go module, as many of the workspace's are, so
// Modules writes one: it requires the SDK and each workspace module the
// module's hand-written Go imports, with their replaces, tidied. Replaces,
// go-sdk/generate and dependency updates own it from then on. A module that
// Tools writes from a tool.yaml starts from what Tools writes.
// Its stale check fails when a hand-written module has no go.mod.
// +generate
func (*DaggerGenerate) Modules(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, modulesFiles, &cs, &err)

	src := modulesFiles.Source(ws)

	names := map[string]string{}
	if _, err = moduleNames(ctx, src, names); err != nil {
		return nil, err
	}

	goVersion, sdkVersion, err := sdk()
	if err != nil {
		return nil, err
	}

	mods, err := gomodule.GoModContents(ctx, src)
	if err != nil {
		return nil, err
	}

	paths, err := modulePaths(mods)
	if err != nil {
		return nil, err
	}

	authored, err := attributesdirectory.WithoutGenerated(ctx, src)
	if err != nil {
		return nil, err
	}

	out := src
	for _, dir := range slices.Sorted(maps.Keys(names)) {
		has, err := started(ctx, src, dir)
		if err != nil {
			return nil, err
		}

		if has {
			continue
		}

		imports, err := goImports(ctx, authored, dir, names)
		if err != nil {
			return nil, err
		}

		mod := startingGoMod(names[dir], goVersion, sdkVersion, required(imports, paths))

		files, err := withGoMod(ctx, out, out.Directory(dir), dir, mod)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", dir, err)
		}

		out = out.WithDirectory(dir, files)
	}

	return out.Changes(src), nil
}

// started reports whether the module in dir needs no go.mod from Modules: it has
// one, or Tools writes it from a tool.yaml.
func started(ctx context.Context, src *dagger.Directory, dir string) (bool, error) {
	for _, file := range []string{goModFile, record.File} {
		found, err := src.Exists(ctx, path.Join(dir, file))
		if err != nil {
			return false, fmt.Errorf("look for %s in %s: %w", file, dir, err)
		}

		if found {
			return true, nil
		}
	}

	return false, nil
}

// modulePaths returns the module path of each go.mod of mods, by directory,
// but a Dagger module's, dagger/<name>, which no other module imports.
func modulePaths(mods map[string]string) (map[string]string, error) {
	out := map[string]string{}

	for dir, contents := range mods {
		file := path.Join(dir, goModFile)

		p := modfile.ModulePath([]byte(contents))
		if p == "" {
			return nil, fmt.Errorf("%s names no module", file)
		}

		if !strings.HasPrefix(p, "dagger/") {
			out[p] = dir
		}
	}

	return out, nil
}

// goImports returns what the hand-written Go files of the module in dir import,
// among authored, the workspace without generated files: those in dir and
// below it, but in a module below it, of names, each module's directory.
func goImports(
	ctx context.Context, authored *dagger.Directory, dir string, names map[string]string,
) ([]string, error) {
	files, err := authored.Glob(ctx, path.Join(dir, gomodule.GoSources))
	if err != nil {
		return nil, fmt.Errorf("find the Go files of %s: %w", dir, err)
	}

	var out []string

	for _, file := range files {
		if owner(names, file) != dir {
			continue
		}

		contents, err := authored.File(file).Contents(ctx)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", file, err)
		}

		parsed, err := parser.ParseFile(token.NewFileSet(), file, contents, parser.ImportsOnly)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", file, err)
		}

		for _, spec := range parsed.Imports {
			imported, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", file, err)
			}

			out = append(out, imported)
		}
	}

	slices.Sort(out)

	return slices.Compact(out), nil
}

// required returns the workspace modules, of paths, by module path, that
// provide imports: of each import, the module whose path is the longest that
// it is or lies below.
func required(imports []string, paths map[string]string) []string {
	var out []string

	for _, imported := range imports {
		best := ""
		for p := range paths {
			if (imported == p || strings.HasPrefix(imported, p+"/")) && len(p) > len(best) {
				best = p
			}
		}

		if best != "" && !slices.Contains(out, best) {
			out = append(out, best)
		}
	}

	slices.Sort(out)

	return out
}

// startingGoMod returns the go.mod a module named name starts from: the
// workspace's go directive, and requirements of the SDK and of each workspace
// module of requires, unpublished.
func startingGoMod(name, goVersion, sdkVersion string, requires []string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "module dagger/%s\n\ngo %s\n\n", name, goVersion)
	fmt.Fprintf(&b, "require (\n\t%s %s\n", sdkModule, sdkVersion)

	for _, p := range requires {
		fmt.Fprintf(&b, "\t%s %s\n", p, unpublished)
	}

	b.WriteString(")\n")

	return b.String()
}
