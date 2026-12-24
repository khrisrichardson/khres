// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/module"
	"github.com/khrisrichardson/khres/modules/golang/go/pkg/registration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/declarations"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	pinsapply "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/apply"
	"github.com/khrisrichardson/khres/pkg/project"

	"dagger/transform/internal/dagger"
)

// registrationsFile is the Go file Registrations writes in each Dagger module
// that reads the declarations.
const registrationsFile = "registrations.gen.go"

// lookupsFile is the Go file Registrations writes in each Dagger module that
// asks a pin's source what it holds.
const lookupsFile = "lookups.gen.go"

// daggerModuleManifest is the file that makes its directory a Dagger module.
const daggerModuleManifest = "dagger-module.toml"

// registrationsFiles is what Registrations reads, the workspace's Go files and
// modules, and writes: the registrations file of each module that reads the
// declarations, which no other generator writes.
var registrationsFiles = declaration.Files{
	Inputs: slices.Concat(
		declaration.ModuleConfig, []string{module.GoSources, module.GoMods},
	),
	Outputs: []declaration.Output{{
		Kind: declaration.Exclusive,
		Paths: []string{
			"**/" + registrationsFile, "**/" + lookupsFile, "**/" + advisorySourcesFile,
		},
	}},
}

// registryFunctions are the functions a package registers through: a stand-in
// or collection, a kind of part, an SDK's generator, and the order of a pin's
// values, by which the reconcile holds a floor to rises.
var registryFunctions = []any{
	discovery.Register, declaration.RegisterPart,
	declarations.RegisterBuiltin, khrespins.RegisterOrder,
}

// readerFunctions are the functions that read every module's declarations,
// which need every registrant imported.
var readerFunctions = []any{declarations.Generators, declarations.Checks}

// lookupRegistries are the functions a package registers through how it looks up
// a pin at its source, and lookupReaders those that ask what is registered.
var (
	lookupRegistries = []any{
		pinsapply.RegisterReleaseFiles, pinsapply.RegisterArchives, pinsapply.RegisterVersions,
	}
	lookupReaders = []any{
		pinsapply.ReleaseFiles, pinsapply.RegisteredArchives, pinsapply.RegisteredVersions,
	}
)

// Registrations writes the one list of packages that register with the engine.
//
// It writes the list in each Dagger module of this workspace that reads the
// declarations of every module.
//
// A program has what a package registers only when it imports the package, so a
// program that reads every module's declarations, as the reconcile does,
// imports every package that registers a stand-in, a kind of part, an SDK or
// the order of a pin's values. Registrations finds those packages, the Go
// packages whose init calls a registry's function, and writes
// registrations.gen.go, which imports each for its init, in each Dagger module
// whose package, or a package it imports, calls a function that reads the
// declarations. A new registrant reaches every reader with no edit, and no two
// readers' lists can differ, since each is the same file. A library or engine
// module never reads them: one that does fails the generator, which names it,
// since the registrants are this workspace's, not the module's.
//
// In each module that looks up pins at their sources, as Apply does, it writes
// lookups.gen.go the same way, which imports each package that registers how. A
// reader of the declarations asks no source, so its list has none of them.
//
// In each module that writes or applies the advisories, it writes
// advisories.gen.go the same way: it imports each package that registers a
// source of advisories, and joins the variables in which each states the
// files it pins and what it raises, so the declarations of the generators
// that write and apply the advisories name no ecosystem.
// +generate
func (*Transform) Registrations(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, registrationsFiles, &cs, &err)

	source := registrationsFiles.Source(ws)
	files := directory.Tree{Directory: source}

	written, err := registrations(ctx, files)
	if err != nil {
		return nil, err
	}

	old, err := leftOver(ctx, files, written)
	if err != nil {
		return nil, err
	}

	out := source.WithoutFiles(old)
	for file, contents := range written {
		out = out.WithNewFile(file, contents)
	}

	return out.Changes(source), nil
}

// A use is one registry whose registrants a reader imports: the file each
// reading module gets, the functions that read the registry, and the file's
// contents.
type use struct {
	file     string
	readers  []any
	contents func(ctx context.Context, source tree.Tree) (string, error)
}

// uses are the registries Registrations writes a file for: the engine's,
// which every reader of the declarations needs, the lookups', which moving a pin
// asks, and the advisories', which declare what applying the advisories reads and
// writes.
var uses = []use{
	{file: registrationsFile, readers: readerFunctions, contents: engineRegistrations},
	{file: lookupsFile, readers: lookupReaders, contents: lookupRegistrations},
	{file: advisorySourcesFile, readers: advisoryReaders, contents: advisorySources},
}

// registrations returns the file of each use in each Dagger module of source
// that reads its registry, by its path.
func registrations(ctx context.Context, source tree.Tree) (map[string]string, error) {
	var refused []string

	out := map[string]string{}

	for _, u := range uses {
		reads, err := functionsOf(u.readers)
		if err != nil {
			return nil, err
		}

		modules, err := readingModules(ctx, source, reads)
		if err != nil {
			return nil, err
		}

		if len(modules) == 0 {
			continue
		}

		contents, err := u.contents(ctx, source)
		if err != nil {
			return nil, err
		}

		for _, dir := range modules {
			if _, ok := project.Of(dir); ok {
				refused = append(refused, dir)

				continue
			}

			out[path.Join(dir, u.file)] = contents
		}
	}

	if len(refused) > 0 {
		slices.Sort(refused)

		return nil, fmt.Errorf(
			"%s read a registry, but a library or engine module "+
				"names no workspace's registrants: read it from a module of the "+
				"workspace instead", strings.Join(slices.Compact(refused), ", "))
	}

	return out, nil
}

// leftOver returns the files of source that Registrations wrote before and that
// written lacks: those of a module that no longer reads their registry, sorted.
func leftOver(
	ctx context.Context, source tree.Tree, written map[string]string,
) ([]string, error) {
	var out []string

	for _, u := range uses {
		files, err := source.Glob(ctx, "**/"+u.file)
		if err != nil {
			return nil, fmt.Errorf("find %s files: %w", u.file, err)
		}

		for _, file := range files {
			if _, ok := written[file]; !ok {
				out = append(out, file)
			}
		}
	}

	slices.Sort(out)

	return out, nil
}

// engineRegistrations returns the registrations file: a blank import of each
// package of source that registers with the engine.
func engineRegistrations(ctx context.Context, source tree.Tree) (string, error) {
	return registrationsSource(ctx, source, registryFunctions,
		"// A package that registers with the engine is found, not listed;\n"+
			"// reconcile writes this file again.\n",
		"// The packages that register a stand-in, a kind of part, an SDK or the order\n"+
			"// of a pin's values, each imported for its init, so this module reads every\n"+
			"// declaration.\n")
}

// lookupRegistrations returns the lookups file: a blank import of each package of
// source that registers how it looks up a pin.
func lookupRegistrations(ctx context.Context, source tree.Tree) (string, error) {
	return registrationsSource(ctx, source, lookupRegistries,
		"// A package that registers how pins are looked up is found, not listed;\n"+
			"// reconcile writes this file again.\n",
		"// The packages that register how a pin is looked up at its source, each\n"+
			"// imported for its init, so this module can ask every source.\n")
}

// readingModules returns the directories of the Dagger modules of source, by
// their dagger-module.toml, whose package, or a package it imports, calls one
// of reads, sorted.
func readingModules(
	ctx context.Context, source tree.Tree, reads []registration.Function,
) ([]string, error) {
	readers, err := registration.Readers(ctx, source, reads...)
	if err != nil {
		return nil, err
	}

	reaching := map[string]bool{}

	for _, r := range readers {
		reaching[r.Dir] = true

		importers, importErr := registration.Importers(ctx, source, r.ImportPath)
		if importErr != nil {
			return nil, importErr
		}

		for dir := range importers {
			reaching[dir] = true
		}
	}

	configs, err := source.Glob(ctx, "**/"+daggerModuleManifest)
	if err != nil {
		return nil, fmt.Errorf("find %s files: %w", daggerModuleManifest, err)
	}

	var out []string

	for _, config := range configs {
		if dir := path.Dir(config); reaching[dir] {
			out = append(out, dir)
		}
	}

	slices.Sort(out)

	return out, nil
}

// functionsOf returns each of fns, package-level functions, as a
// registration.Function.
func functionsOf(fns []any) ([]registration.Function, error) {
	out := make([]registration.Function, 0, len(fns))

	for _, fn := range fns {
		f, err := registration.FunctionOf(fn)
		if err != nil {
			return nil, err
		}

		out = append(out, f)
	}

	return out, nil
}

// registrationsSource returns a Go file that imports, for its init, each package
// of source that registers through one of registries. Its header starts with
// about, and imports is the comment of the list.
func registrationsSource(
	ctx context.Context, source tree.Tree, registries []any, about, imports string,
) (string, error) {
	functions, err := functionsOf(registries)
	if err != nil {
		return "", err
	}

	registrants, err := registration.Registrants(ctx, source, functions...)
	if err != nil {
		return "", err
	}

	var b strings.Builder

	b.WriteString("// Code generated by transform/registrations. DO NOT EDIT.\n" + about + "\n")
	b.WriteString("package main\n\n" + imports + "import (\n")

	for _, r := range registrants {
		b.WriteString("\t_ " + strconv.Quote(r.ImportPath) + "\n")
	}

	b.WriteString(")\n")

	return b.String(), nil
}
