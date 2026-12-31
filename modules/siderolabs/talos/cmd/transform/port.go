// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"go/parser"
	"go/token"
	"maps"
	pathpkg "path"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/mod/modfile"

	gomodule "github.com/khrisrichardson/khres/modules/golang/go/pkg/module"
	"github.com/khrisrichardson/khres/modules/golang/go/pkg/proxy"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery/directory"
	attributesdirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/attributes/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"
	"github.com/khrisrichardson/khres/modules/siderolabs/talos/pkg/compat"
	"github.com/khrisrichardson/khres/modules/siderolabs/talos/pkg/port"
	"github.com/khrisrichardson/khres/modules/siderolabs/talos/pkg/releases"

	"dagger.io/dagger/core"

	"dagger/talos-transform/internal/dagger"
)

// portFiles is what Port reads, the Go packages that port Talos code, the
// pins that name the Talos release, .gitattributes, which says which are
// generated, and the update policy, which says where Go reads modules, and
// writes: the versions their modules hold, and what tidying them derives.
var portFiles = declaration.Files{
	Inputs: slices.Concat(
		gomodule.PackageFiles, []string{releases.Files, declaration.AttributesFiles, proxy.File}),
	Outputs: []declaration.Output{
		{Kind: declaration.Shared, Paths: []string{gomodule.GoMods}, Part: gomodule.GoReplaces()},
		{Kind: declaration.Shared, Paths: gomodule.GoModFiles, Part: gomodule.Tidy()},
	},
}

// Port holds each module that ports Talos code at the versions Talos builds with.
//
// A Go file marked //talos:ports github.com/siderolabs/talos copies Talos code,
// such as cosign-validate's image verification, which behaves as a Talos node
// does only when it is built with the libraries Talos builds with. Port holds
// the libraries that decide what the port accepts: every module its imports
// reach, from the publishers of the modules it imports directly, that the
// pinned Talos release requires, at the version Talos's go.mod requires. It
// also holds each module Talos requires that the module reaches only through
// those, such as go-tuf behind sigstore: they were built against its Talos
// version, and nothing else in the module needs another. It drops any other
// held version, then tidies the module. A general library the module also
// reaches by another path keeps its own version and fixes. A version it holds can
// change what the module reaches, so it holds again until nothing changes. So
// the port moves with the Talos pin, and an update of one library cannot move it
// apart. Its stale check fails when a held version differs from Talos's.
// +generate
func (*TalosTransform) Port(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, portFiles, &cs, &err)

	src, err := directory.Resolved(ctx, ws, portFiles)
	if err != nil {
		return nil, err
	}

	authored, err := attributesdirectory.WithoutGenerated(ctx, src)
	if err != nil {
		return nil, err
	}

	ports, err := port.Find(ctx, authored)
	if err != nil || len(ports) == 0 {
		return src.Changes(src), err
	}

	tags, err := talosTags(ctx, src)
	if err != nil {
		return nil, err
	}

	if len(tags) != 1 {
		return nil, fmt.Errorf("a port of Talos code matches one Talos release, but the pins name %d: %s",
			len(tags), strings.Join(tags, ", "))
	}

	contents, err := core.Git(compat.Repo).Tag(tags[0]).Tree().File("go.mod").Contents(ctx)
	if err != nil {
		return nil, fmt.Errorf("read the go.mod of Talos %s: %w", tags[0], err)
	}

	talos, err := modfile.ParseLax("go.mod", []byte(contents), nil)
	if err != nil {
		return nil, fmt.Errorf("parse the go.mod of Talos %s: %w", tags[0], err)
	}

	out := src

	for _, p := range ports {
		file := p.File

		dir, err := nearestDir(ctx, src, pathpkg.Dir(file), "go.mod")
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}

		held, err := heldModule(ctx, src, file, dir, talos)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}

		out = out.WithFile(pathpkg.Join(dir, "go.mod"), held.File("go.mod")).
			WithFile(pathpkg.Join(dir, "go.sum"), held.File("go.sum"))
	}

	return out.Changes(src), nil
}

// nearestDir returns the nearest directory at or above dir that holds a file name.
func nearestDir(ctx context.Context, src *dagger.Directory, dir, name string) (string, error) {
	for {
		ok, err := src.Exists(ctx, pathpkg.Join(dir, name))
		if err != nil {
			return "", err
		}

		if ok {
			return dir, nil
		}

		if dir == "." || dir == "/" {
			return "", fmt.Errorf("no %s is at or above it", name)
		}

		dir = pathpkg.Dir(dir)
	}
}

// heldModule returns the module at dir with each module the port file imports and
// talos requires held at talos's version, and no other version held, tidied.
func heldModule(
	ctx context.Context, src *dagger.Directory, file, dir string, talos *modfile.File,
) (*dagger.Directory, error) {
	code, err := src.File(file).Contents(ctx)
	if err != nil {
		return nil, err
	}

	goMod := pathpkg.Join(dir, "go.mod")

	mod, err := src.File(goMod).Contents(ctx)
	if err != nil {
		return nil, err
	}

	imports, err := thirdPartyImports(code)
	if err != nil {
		return nil, err
	}

	err = settle(mod, func(mod string) (string, error) {
		held, holdErr := holdOnce(ctx, src, dir, imports, mod, talos)
		if holdErr != nil {
			return "", holdErr
		}

		src = held

		return held.File(goMod).Contents(ctx)
	})
	if err != nil {
		return nil, err
	}

	return src.Directory(dir), nil
}

// maxRounds is how many times settle holds a module's versions before it gives
// up: a new minor version of Talos has taken three.
const maxRounds = 10

// settle calls round with a go.mod, then with each one round returns, until round
// returns the one it was given. A library held at another version can require
// other modules, so what a module reaches, and with it what to hold, is known
// only once the go.mod names the versions held.
func settle(mod string, round func(mod string) (string, error)) error {
	for range maxRounds {
		held, err := round(mod)
		if err != nil {
			return err
		}

		if held == mod {
			return nil
		}

		mod = held
	}

	return fmt.Errorf("the versions to hold still change after %d rounds", maxRounds)
}

// holdOnce returns src with go.mod mod of the module at dir holding the versions
// holdVersions chooses from what the module reaches in src, tidied.
func holdOnce(
	ctx context.Context, src *dagger.Directory, dir string, imports []string,
	mod string, talos *modfile.File,
) (*dagger.Directory, error) {
	reached, err := reachedModules(ctx, src, dir, imports)
	if err != nil {
		return nil, err
	}

	graph, err := packagesOf(ctx, src, dir)
	if err != nil {
		return nil, err
	}

	edited, err := holdVersions(imports, reached, graph, mod, talos)
	if err != nil {
		return nil, err
	}

	withGoMod := src.WithNewFile(pathpkg.Join(dir, "go.mod"), edited)

	g, err := toolchain(ctx, withGoMod)
	if err != nil {
		return nil, err
	}

	return withGoMod.WithChanges(g.
		WithWorkDir(dir).
		Mod().
		Tidy().
		Changes()), nil
}

// thirdPartyImports returns the packages a Go file imports from outside the
// standard library: those whose first path element names a host.
func thirdPartyImports(code string) ([]string, error) {
	f, err := parser.ParseFile(token.NewFileSet(), "port.go", code, parser.ImportsOnly)
	if err != nil {
		return nil, err
	}

	var imports []string

	for _, spec := range f.Imports {
		path, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			return nil, fmt.Errorf("read the import %s: %w", spec.Path.Value, err)
		}

		if host, _, _ := strings.Cut(path, "/"); strings.Contains(host, ".") {
			imports = append(imports, path)
		}
	}

	return imports, nil
}

// moduleOf is the go list template that prints a package's module path.
const moduleOf = "{{with .Module}}{{.Path}}{{end}}"

// reachedModules returns the modules of every package imports reach, built in
// the module at dir of src, as go list reports them.
func reachedModules(
	ctx context.Context, src *dagger.Directory, dir string, imports []string,
) (map[string]bool, error) {
	args := append([]string{"go", "list", "-deps", "-f", moduleOf}, imports...)

	g, err := toolchain(ctx, src)
	if err != nil {
		return nil, err
	}

	out, err := g.WithWorkDir(dir).Ctr().
		WithEnvVariable("GOWORK", "off").
		WithExec(args).
		Stdout(ctx)
	if err != nil {
		return nil, fmt.Errorf("list what the port reaches: %w", declaration.Explain(err))
	}

	reached := map[string]bool{}
	for module := range strings.FieldsSeq(out) {
		reached[module] = true
	}

	return reached, nil
}

// publisher returns who publishes a module, the host and its first path element,
// such as github.com/sigstore.
func publisher(module string) string {
	parts := strings.SplitN(module, "/", 3)

	return strings.Join(parts[:min(2, len(parts))], "/")
}

// holdVersions returns go.mod mod with a replace holding, at talos's version,
// each module reached that talos requires and whose publisher publishes a module
// imports come from, and each module talos requires that graph reaches only
// through those, and without any other replace that holds a module at a
// version: a port follows Talos alone.
func holdVersions(
	imports []string, reached map[string]bool, graph packageGraph, mod string, talos *modfile.File,
) (string, error) {
	f, err := modfile.Parse("go.mod", []byte(mod), nil)
	if err != nil {
		return "", fmt.Errorf("read the module file: %w", err)
	}

	publishers := map[string]bool{}

	for _, path := range imports {
		if module := requiredModule(f, path); module != "" {
			publishers[publisher(module)] = true
		}
	}

	held := map[string]string{}

	for _, r := range talos.Require {
		if reached[r.Mod.Path] && publishers[publisher(r.Mod.Path)] {
			held[r.Mod.Path] = r.Mod.Version
		}
	}

	holdConfined(held, graph, talos)

	for _, r := range slices.Clone(f.Replace) {
		if r.New.Version != "" && r.Old.Path == r.New.Path {
			if dropErr := f.DropReplace(r.Old.Path, r.Old.Version); dropErr != nil {
				return "", fmt.Errorf("drop the replace of %s: %w", r.Old.Path, dropErr)
			}
		}
	}

	f.Cleanup()

	out, err := f.Format()
	if err != nil || len(held) == 0 {
		return string(out), err
	}

	var b strings.Builder
	b.WriteString(strings.TrimRight(string(out), "\n") + "\n\n" + heldComment + "replace (\n")

	for _, module := range slices.Sorted(maps.Keys(held)) {
		fmt.Fprintf(&b, "\t%s => %s %s\n", module, module, held[module])
	}

	b.WriteString(")\n")

	return b.String(), nil
}

// heldComment heads the replace block Port writes, giving the reason the replaces
// check asks of every replace.
const heldComment = `// The libraries this module's port of Talos code reaches from the publishers
// of its imports, and those the module reaches only through them, held at the
// versions the pinned Talos release builds with, so the port behaves as a
// Talos node does.
`

// requiredModule returns the module of f's requirements that provides package
// path, the longest whose path is path or a prefix of it, or "" for none.
func requiredModule(f *modfile.File, path string) string {
	best := ""

	for _, r := range f.Require {
		provides := path == r.Mod.Path || strings.HasPrefix(path, r.Mod.Path+"/")
		if provides && len(r.Mod.Path) > len(best) {
			best = r.Mod.Path
		}
	}

	return best
}

// packageGraph is the Go packages a module builds: the module of each, what
// each imports, and which are the module's own.
type packageGraph struct {
	module  map[string]string
	imports map[string][]string
	own     []string
}

// packagesFormat is the go list template that prints a package, its module,
// whether that is the main module, and its imports.
const packagesFormat = `{{.ImportPath}} {{with .Module}}{{.Path}} {{.Main}}{{end}}|` +
	`{{join .Imports " "}}`

// packagesOf returns the package graph of the module at dir of src, as go list
// reports it.
func packagesOf(ctx context.Context, src *dagger.Directory, dir string) (packageGraph, error) {
	g, err := toolchain(ctx, src)
	if err != nil {
		return packageGraph{}, err
	}

	out, err := g.WithWorkDir(dir).Ctr().
		WithEnvVariable("GOWORK", "off").
		WithExec([]string{"go", "list", "-deps", "-f", packagesFormat, "./..."}).
		Stdout(ctx)
	if err != nil {
		return packageGraph{}, fmt.Errorf("list the module's packages: %w", declaration.Explain(err))
	}

	return parsePackages(out), nil
}

// parsePackages reads the lines packagesFormat prints.
func parsePackages(out string) packageGraph {
	g := packageGraph{module: map[string]string{}, imports: map[string][]string{}}

	for line := range strings.Lines(out) {
		head, imports, _ := strings.Cut(strings.TrimSpace(line), "|")
		fields := strings.Fields(head)

		if len(fields) == 0 {
			continue
		}

		pkg := fields[0]
		if len(fields) > 1 {
			g.module[pkg] = fields[1]
		}

		if len(fields) > 2 && fields[2] == "true" {
			g.own = append(g.own, pkg)
		}

		g.imports[pkg] = strings.Fields(imports)
	}

	return g
}

// holdConfined adds to held, at talos's version, each module talos requires
// that graph reaches only through held modules: one every import path to it
// passes through a held module, such as a library only a held one uses. The
// held modules were built and tested against it at that version, and nothing
// else in the module needs it at another. Holding one can confine another, so
// it repeats until none is added.
func holdConfined(held map[string]string, graph packageGraph, talos *modfile.File) {
	built := map[string]bool{}
	for _, module := range graph.module {
		built[module] = true
	}

	for {
		free := freeModules(graph, held)
		added := false

		for _, r := range talos.Require {
			_, isHeld := held[r.Mod.Path]
			if !isHeld && built[r.Mod.Path] && !free[r.Mod.Path] {
				held[r.Mod.Path] = r.Mod.Version
				added = true
			}
		}

		if !added {
			return
		}
	}
}

// freeModules returns the modules graph reaches from its own packages without
// passing through a package of a held module.
func freeModules(graph packageGraph, held map[string]string) map[string]bool {
	free := map[string]bool{}
	seen := map[string]bool{}
	stack := slices.Clone(graph.own)

	for len(stack) > 0 {
		pkg := stack[len(stack)-1]
		stack = stack[:len(stack)-1]

		if seen[pkg] {
			continue
		}

		seen[pkg] = true

		module := graph.module[pkg]
		if _, isHeld := held[module]; isHeld {
			continue
		}

		free[module] = true

		stack = append(stack, graph.imports[pkg]...)
	}

	return free
}
