// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package registrations writes the list of the packages that register with each
// registry, for the module's Registrations generator, from any tree.
package registrations

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/module"
	"github.com/khrisrichardson/khres/modules/golang/go/pkg/registration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/declarations"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/advisories"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/advisories/marked"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	pinsapply "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/apply"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/registry"
	"github.com/khrisrichardson/khres/pkg/project"
)

// Inputs are the patterns of the files Edits reads: the workspace's Dagger
// modules and its Go files.
var Inputs = slices.Concat(
	declaration.ModuleConfig, []string{module.GoSources, module.GoMods},
)

// File is the Go file Edits writes in each Dagger module that reads the
// declarations.
const File = "registrations.gen.go"

// LookupsFile is the Go file Edits writes in each Dagger module that asks a pin's
// source what it holds.
const LookupsFile = "lookups.gen.go"

// daggerModuleManifest is the file that makes its directory a Dagger module.
const daggerModuleManifest = "dagger-module.toml"

// registryFunctions are the functions a package registers through: a stand-in
// or collection, a kind of part, an SDK's generator, and the order of a pin's
// values, by which the reconcile holds a floor to rises. marked's registers the order of
// semantic versions, with khrespins'.
var registryFunctions = []any{
	discovery.Register, declaration.RegisterPart,
	declarations.RegisterBuiltin, khrespins.RegisterOrder, marked.RegisterOrder,
}

// readerFunctions are the functions that read every module's declarations,
// which need every registrant imported.
var readerFunctions = []any{declarations.Generators, declarations.Checks}

// lookupRegistries are the functions a package registers through how it looks up
// a pin at its source, and lookupReaders those that ask what is registered.
var (
	lookupRegistries = []any{
		pinsapply.RegisterReleaseFiles, pinsapply.RegisterArchives, pinsapply.RegisterVersions,
		pinsapply.RegisterBuildDates, pinsapply.RegisterArchiveDates, registry.Register,
	}
	lookupReaders = []any{
		pinsapply.ReleaseFiles, pinsapply.RegisteredArchives, pinsapply.RegisteredVersions,
		pinsapply.BuildDates, pinsapply.RegisteredArchiveDates,
	}
)

// Edits returns the edits that write the file of each registry in each Dagger
// module of source, the workspace, that reads it, and that remove one from a
// module that no longer does.
func Edits(ctx context.Context, source tree.Tree) (tree.Edits, error) {
	written, err := registrations(ctx, source)
	if err != nil {
		return nil, err
	}

	old, err := leftOver(ctx, source, written)
	if err != nil {
		return nil, err
	}

	edits := make(tree.Edits, 0, len(written)+len(old))

	for _, file := range slices.Sorted(maps.Keys(written)) {
		edits = append(edits, tree.Write(file, written[file]))
	}

	for _, file := range old {
		edits = append(edits, tree.Remove(file))
	}

	return edits, nil
}

// A use is one registry whose registrants a reader imports: the file each
// reading module gets, the functions that read the registry, and the file's
// contents. A registry with registries, the functions a package registers through, may
// be read by a module that others load, when each registrant is a package they get with it.
type use struct {
	file       string
	readers    []any
	registries []any
	contents   func(ctx context.Context, source tree.Tree) (string, error)
}

// uses are the registries Edits writes a file for: the engine's,
// which every reader of the declarations needs, the lookups', which moving a pin
// asks, and the advisories', which declare what applying the advisories reads and
// writes. The last two are of packages that know a source, whatever the workspace. The
// engine's is of this workspace's declarations, so no module that others load reads it.
var uses = []use{
	{file: File, readers: readerFunctions, contents: engineRegistrations},
	{
		file: LookupsFile, readers: lookupReaders,
		registries: lookupRegistries, contents: lookupRegistrations,
	},
	{
		file: AdvisorySourcesFile, readers: advisoryReaders,
		registries: []any{advisories.Register}, contents: advisorySources,
	},
}

// registrations returns the file of each use in each Dagger module of source
// that reads its registry, by its path.
func registrations(ctx context.Context, source tree.Tree) (map[string]string, error) {
	var refused []error

	out := map[string]string{}

	for i := range uses {
		u := &uses[i]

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

		own, err := u.own(ctx, source)
		if err != nil {
			return nil, err
		}

		for _, dir := range modules {
			if _, ok := project.Of(dir); ok && own != "" {
				refused = append(refused, fmt.Errorf("%s reads a registry, and is a module that "+
					"others load, but %s: read it from a module of the workspace instead", dir, own))

				continue
			}

			out[path.Join(dir, u.file)] = contents
		}
	}

	if len(refused) > 0 {
		return nil, errors.Join(refused...)
	}

	return out, nil
}

// own returns what of the registry of u is source's own, which a module that others load
// can't name, or nothing when each registrant is a package of a project.
func (u *use) own(ctx context.Context, source tree.Tree) (string, error) {
	if u.registries == nil {
		return "what registers is the workspace's to choose", nil
	}

	functions, err := functionsOf(u.registries)
	if err != nil {
		return "", err
	}

	registrants, err := registration.Registrants(ctx, source, functions...)
	if err != nil {
		return "", err
	}

	for _, r := range registrants {
		if _, ok := project.Of(r.Dir); !ok {
			return r.ImportPath + ", which registers with it, is the workspace's own", nil
		}
	}

	return "", nil
}

// leftOver returns the files of source that Edits wrote before and that
// written lacks: those of a module that no longer reads their registry, sorted.
func leftOver(
	ctx context.Context, source tree.Tree, written map[string]string,
) ([]string, error) {
	var out []string

	for i := range uses {
		u := &uses[i]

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
