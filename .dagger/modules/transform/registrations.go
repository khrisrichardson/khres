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

	"dagger/transform/internal/dagger"
)

// registrationsFile is the Go file Registrations writes in each Dagger module
// that reads the declarations.
const registrationsFile = "registrations.gen.go"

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
		Kind:  declaration.Exclusive,
		Paths: []string{"**/" + registrationsFile, "**/" + advisorySourcesFile},
	}},
}

// registryFunctions are the functions a package registers through: a stand-in
// or collection, a kind of part, an SDK's generator, the order of a pin's
// values, by which the reconcile holds a floor to rises, and what reads the
// files of GitHub releases, by which Apply looks up a pin.
var registryFunctions = []any{
	discovery.Register, declaration.RegisterPart,
	declarations.RegisterBuiltin, khrespins.RegisterOrder,
	pinsapply.RegisterReleaseFiles,
}

// readerFunctions are the functions that read every module's declarations,
// which need every registrant imported.
var readerFunctions = []any{declarations.Generators, declarations.Checks}

// Registrations writes the one list of packages that register with the engine.
//
// It writes the list in each Dagger module of this workspace that reads the
// declarations of every module.
//
// A program has what a package registers only when it imports the package, so a
// program that reads every module's declarations, as the reconcile does,
// imports every package that registers a stand-in, a kind of part, an SDK, or
// how a pin's values are ordered or looked up. Registrations finds those packages, the Go
// packages whose init calls a registry's function, and writes
// registrations.gen.go, which imports each for its init, in each Dagger module
// whose package, or a package it imports, calls a function that reads the
// declarations. A new registrant reaches every reader with no edit, and no two
// readers' lists can differ, since each is the same file. A library or engine
// module never reads them: one that does fails the generator, which names it,
// since the registrants are this workspace's, not the module's.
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

	written, err := registrations(ctx, directory.Tree{Directory: source})
	if err != nil {
		return nil, err
	}

	old, err := source.Glob(ctx, "**/"+registrationsFile)
	if err != nil {
		return nil, fmt.Errorf("find %s files: %w", registrationsFile, err)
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
// which every reader of the declarations needs, and the advisories', which
// declare what applying the advisories reads and writes.
var uses = []use{
	{file: registrationsFile, readers: readerFunctions, contents: engineRegistrations},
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
			if _, ok := projectOf(dir); ok {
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

// engineRegistrations returns the registrations file: a blank import of each
// package of source that registers with the engine.
func engineRegistrations(ctx context.Context, source tree.Tree) (string, error) {
	registries, err := functionsOf(registryFunctions)
	if err != nil {
		return "", err
	}

	registrants, err := registration.Registrants(ctx, source, registries...)
	if err != nil {
		return "", err
	}

	return registrationsSource(registrants), nil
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

// registrationsSource returns the registrations file that imports each of
// registrants for its init.
func registrationsSource(registrants []registration.Package) string {
	var b strings.Builder

	b.WriteString("// Code generated by transform/registrations. DO NOT EDIT.\n")
	b.WriteString("// A package that registers with the engine is found, not listed;\n")
	b.WriteString("// reconcile writes this file again.\n\n")
	b.WriteString("package main\n\n")
	b.WriteString("// The packages that register a stand-in, a kind of part, an SDK, or how a\n")
	b.WriteString("// pin's values are ordered or looked up, each imported for its init, so this\n")
	b.WriteString("// module reads every declaration.\n")
	b.WriteString("import (\n")

	for _, r := range registrants {
		b.WriteString("\t_ " + strconv.Quote(r.ImportPath) + "\n")
	}

	b.WriteString(")\n")

	return b.String()
}
