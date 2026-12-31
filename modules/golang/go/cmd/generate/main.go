// Package main is a Dagger module of Go's generators for the workspace: the
// go.mod a new module starts from, what go mod tidy, go fix and the repository's
// own modules call for in each, and the newest releases of what they require.
//
// A generator that finds no Go module changes nothing and does not fail: beside
// it, Modules may be writing the first.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/mod/modfile"

	gomodule "github.com/khrisrichardson/khres/modules/golang/go/pkg/module"
	"github.com/khrisrichardson/khres/modules/golang/go/pkg/private"
	daggertoml "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/dagger/toml"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	attributesdirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/attributes/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"

	"dagger.io/dagger/core"

	"dagger/go-generate/internal/dagger"
)

// GoGenerate writes the workspace's Go modules, and what Go's tools rewrite in
// them.
type GoGenerate struct {
	// +private
	MovedElsewhere bool
	// +private
	PrivateModules *dagger.Directory
}

// New sets what the generators follow.
func New(
	// Whether something else moves the direct requirements, as one that applies a
	// lookup's report does, so that update moves none.
	// +optional
	movedElsewhere bool,
	// The Go modules that update-policy.yaml's env names as private, laid out as a Go
	// module proxy serves them, so that the generators need no access to their hosts. One that
	// is not there is fetched from its own host. update leaves one that is there at its
	// version, and move-to moves it.
	// +optional
	privateModules *dagger.Directory,
) *GoGenerate {
	return &GoGenerate{MovedElsewhere: movedElsewhere, PrivateModules: privateModules}
}

// goMod is this module's own go.mod. A module Modules starts gets the same go
// directive and dagger.io/dagger version, so it matches the SDK that builds it.
//
//go:embed go.mod
var goMod []byte

// sdkModule is the module path of the Dagger Go SDK.
const sdkModule = "dagger.io/dagger"

// goModFile is the name of a Go module's manifest.
const goModFile = "go.mod"

// moduleFile is the file that makes a directory a Dagger module.
const moduleFile = "dagger-module.toml"

// mainFile is a Dagger module's main package file, which a generator that
// writes the module whole marks with Go's generated header.
const mainFile = "main.go"

// unpublished is the version a go.mod requires another module of the repository
// at, which a replace by its directory then stands for.
const unpublished = "v0.0.0-00010101000000-000000000000"

// modulesFiles is what Modules reads, the Go packages, .gitattributes, which
// says which Go is generated, dagger.toml, which names each module, and each
// module's dagger-module.toml, and writes: the go.mod and go.sum a hand-written
// module starts from, which others own once written.
var modulesFiles = declaration.Files{
	Inputs: slices.Concat(gomodule.PackageFiles,
		[]string{declaration.AttributesFiles, declaration.Config, private.File, "**/" + moduleFile}),
	Outputs: []declaration.Output{{
		Kind: declaration.Shared, Beside: "**/" + moduleFile,
		Paths: []string{goModFile, "go.sum"}, Part: declaration.Seed(),
	}},
}

// Modules writes the go.mod and go.sum of each hand-written module that has none.
//
// A module is a directory dagger.toml records. The SDK writes no go.mod for a
// module inside another Go module, as many of the repository's are, so Modules
// writes one: it requires the SDK and each of the repository's Go modules the
// module's hand-written Go imports, with their replaces, tidied. Replaces,
// go-sdk/generate and dependency updates own it from then on. A module whose
// main.go is generated starts from what its generator writes, and one in another
// language, as its dagger-module.toml's runtime or its scope says, gets none.
// Its stale check fails when a hand-written module has no go.mod.
// +generate
func (g *GoGenerate) Modules(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, modulesFiles, &cs, &err)

	src := modulesFiles.Source(ws)

	names, err := moduleNames(ctx, src)
	if err != nil {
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

	golang, err := g.toolchain(ctx, src)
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

		files, err := gomodule.WithGoMod(ctx, out, out.Directory(dir), dir, mod,
			func(source *core.Directory) *core.Changeset {
				return golang(source).
					WithWorkDir(dir).
					WithEnv("GOWORK", "off").
					Mod().
					Tidy().
					WithExec([]string{"-e"}).
					Changes()
			})
		if err != nil {
			return nil, fmt.Errorf("%s: %w", dir, err)
		}

		out = out.WithDirectory(dir, files)
	}

	return out.Changes(src), nil
}

// goSDK is the name dagger.toml records the Go SDK by.
const goSDK = "go"

// moduleNames returns the name of each of the workspace's own modules in Go, by its
// directory, as the dagger.toml of src records them.
func moduleNames(ctx context.Context, src *dagger.Directory) (map[string]string, error) {
	contents, err := src.File(declaration.Config).Contents(ctx)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", declaration.Config, err)
	}

	byName, err := daggertoml.Modules(contents)
	if err != nil {
		return nil, err
	}

	names := make(map[string]string, len(byName))
	for name, dir := range byName {
		names[dir] = name
	}

	others, err := daggertoml.ModulesOfOthers(ctx, treedirectory.Tree{Directory: src}, goSDK)
	if err != nil {
		return nil, err
	}

	for _, dir := range others {
		delete(names, dir)
	}

	return names, nil
}

// started reports whether the module in dir needs no go.mod from Modules: it has
// one, or its main.go carries Go's generated header, so the generator that
// writes it writes its go.mod too.
func started(ctx context.Context, src *dagger.Directory, dir string) (bool, error) {
	has, err := src.Exists(ctx, path.Join(dir, goModFile))
	if err != nil || has {
		return has, err
	}

	main := path.Join(dir, mainFile)

	if has, err = src.Exists(ctx, main); err != nil || !has {
		return false, err
	}

	contents, err := src.File(main).Contents(ctx)
	if err != nil {
		return false, fmt.Errorf("read %s: %w", main, err)
	}

	return generated(main, contents)
}

// generated reports whether contents, the Go file at file, carries Go's
// generated header, as go/ast reads it.
func generated(file, contents string) (bool, error) {
	parsed, err := parser.ParseFile(token.NewFileSet(), file, contents,
		parser.PackageClauseOnly|parser.ParseComments)
	if err != nil {
		return false, fmt.Errorf("parse %s: %w", file, err)
	}

	return ast.IsGenerated(parsed), nil
}

// sdk returns the go directive and dagger.io/dagger version of this module's
// own go.mod.
func sdk() (goVersion, sdkVersion string, err error) {
	f, err := modfile.ParseLax(goModFile, goMod, nil)
	if err != nil {
		return "", "", fmt.Errorf("parse go.mod: %w", err)
	}

	if f.Go == nil {
		return "", "", errors.New("go.mod has no go directive")
	}

	for _, req := range f.Require {
		if req.Mod.Path == sdkModule {
			return f.Go.Version, req.Mod.Version, nil
		}
	}

	return "", "", errors.New("go.mod does not require " + sdkModule)
}

// owner returns the module directory among modules that file is in, the deepest
// one, or "" when it is in none.
func owner(modules map[string]string, file string) string {
	best := ""

	for dir := range modules {
		rel, err := filepath.Rel(dir, file)
		if err == nil && filepath.IsLocal(rel) && len(dir) > len(best) {
			best = dir
		}
	}

	return best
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
	files, err := authored.Glob(ctx, path.Join(tree.Exactly(dir), gomodule.GoSources))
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

// required returns the repository's modules, of paths, by module path, that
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
// workspace's go directive, and requirements of the SDK and of each module of
// requires, one of the repository's own, unpublished.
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
