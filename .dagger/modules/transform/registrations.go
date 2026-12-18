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

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/discovery"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/ownership/declarations"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/ownership/hold"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/tree"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/tree/directory"
	"github.com/khrisrichardson/khres/modules/golang/go/pkg/registration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/layout"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"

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
		declaration.ModuleConfig, []string{declaration.GoSources, declaration.GoMods},
	),
	Outputs: []declaration.Output{{
		Kind: declaration.Exclusive, Paths: []string{"**/" + registrationsFile},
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

// Registrations writes the one list of packages that register with the engine.
//
// It writes the list in each Dagger module of this workspace that reads the
// declarations of every module.
//
// A program has what a package registers only when it imports the package, so
// a program that reads every module's declarations, as the reconcile does,
// imports every package that registers a stand-in, a kind of part, an SDK or
// the order of a pin's values.
// Registrations finds those packages, the Go packages whose init calls a
// registry's function, and writes registrations.gen.go, which imports each for
// its init, in each Dagger module whose package, or a package it imports,
// calls a function that reads the declarations. A new registrant reaches every
// reader with no edit, and no two readers' lists can differ, since each is the
// same file. A library or engine module never reads them: one that does fails
// the generator, which names it, since the registrants are this workspace's,
// not the module's.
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

// registrations returns the registrations file of each Dagger module of
// source that reads the declarations, by its path.
func registrations(ctx context.Context, source tree.Tree) (map[string]string, error) {
	registries, err := functionsOf(registryFunctions)
	if err != nil {
		return nil, err
	}

	reads, err := functionsOf(readerFunctions)
	if err != nil {
		return nil, err
	}

	registrants, err := registration.Registrants(ctx, source, registries...)
	if err != nil {
		return nil, err
	}

	modules, err := readingModules(ctx, source, reads)
	if err != nil {
		return nil, err
	}

	var refused []string

	out := map[string]string{}

	for _, dir := range modules {
		if _, ok := layout.Project(dir); ok {
			refused = append(refused, dir)

			continue
		}

		out[path.Join(dir, registrationsFile)] = registrationsSource(registrants)
	}

	if len(refused) > 0 {
		return nil, fmt.Errorf(
			"%s read every module's declarations, but a library or engine module "+
				"names no workspace's registrants: read them from a module of the "+
				"workspace instead", strings.Join(refused, ", "))
	}

	return out, nil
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
	b.WriteString("// The packages that register a stand-in, a kind of part, an SDK or the order\n")
	b.WriteString("// of a pin's values, each imported for its init, so this module reads every\n")
	b.WriteString("// declaration.\n")
	b.WriteString("import (\n")

	for _, r := range registrants {
		b.WriteString("\t_ " + strconv.Quote(r.ImportPath) + "\n")
	}

	b.WriteString(")\n")

	return b.String()
}
