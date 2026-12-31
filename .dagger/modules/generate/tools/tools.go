// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package tools writes the tool modules of a workspace from their records and
// the templates, for the module's Tools generator, from any tree. It holds what
// Tool and Installs share with it too: a tool module, its record and its
// templates.
package tools

import (
	"context"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	record "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"
)

// goModFile is the name of a Go module's manifest.
const goModFile = "go.mod"

// goSumFile is the name of the file with the checksums of what a Go module
// requires.
const goSumFile = "go.sum"

// ModuleManifest is a Dagger module's manifest, which go-sdk/generate fills in
// once Tools has written it.
const ModuleManifest = "dagger-module.toml"

// ProjectReadme is the README of a tool module's project, relative to its
// module's directory.
const ProjectReadme = "../../README.md"

// packages stands for the workspace's Go modules, each read as loading its
// packages reads it: its Go files, go.mod and go.sum, what they embed, and
// the modules its go.mod replaces with a directory. The Go module package
// registers it, and finds what it holds.
const packages = "go:module-packages"

// Files is what Generator reads, each module's record and, to tidy a
// new module, the Go packages it builds with, and writes: the files the
// templates own, beside each record; the record's layout, as it marshals the
// record again, whose install form Installs owns; those a new module starts
// from, which others own once written; and the bindings generator's output in
// a flag CLI, which has none, and the version generator's in any other, which
// has no Check to probe for, so it removes them.
var Files = declaration.Files{
	Inputs: []string{packages},
	Outputs: []declaration.Output{
		{
			Kind: declaration.Exclusive, Beside: "**/" + record.File,
			Paths: []string{
				AttributesFile, ".gitignore", "main.go", "command.go", "bindings.go",
			},
		},
		{
			Kind: declaration.Shared, Beside: "**/" + record.File,
			Paths: []string{record.File}, Part: declaration.Layout(),
		},
		{
			Kind: declaration.Shared, Beside: "**/" + record.File,
			Paths: []string{BindingsFile, VersionFile}, Part: declaration.Cleanup(),
		},
		{
			Kind: declaration.Shared, Beside: "**/" + record.File,
			Paths: []string{ModuleManifest, goModFile, goSumFile, ProjectReadme},
			Part:  declaration.Seed(),
		},
	},
}

// Own is the directory of the module that writes the tool modules, this one, which
// each project's README links to.
const Own = ".dagger/modules/generate"

// Edited returns the workspace with edits made, for a tool to run over.
type Edited func(ctx context.Context, edits tree.Edits) (fs.FS, error)

// Generator returns the generator of the workspace's tool modules, which gets the
// workspace with a new module in it, to tidy, from edited, or when that is nil, from
// the tree it is given. The modules are written for the SDK this module uses.
func Generator(edited Edited) *checks.Generator {
	return &checks.Generator{
		Name:  "generate/tools",
		Files: model.Files(Files),
		Edits: func(ctx context.Context, place checks.Place) (tree.Edits, error) {
			mod, err := place.Tree.Contents(ctx, path.Join(Own, goModFile))
			if err != nil {
				return nil, err
			}

			sdk, err := SDKOf(mod)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", Own, err)
			}

			return Edits(ctx, place.Tree, sdk, Own, tidying(place, edited))
		},
	}
}

// Edits returns the edits that write again what the templates own of each tool
// module t records in a tool.yaml, and that write what a new one starts from
// where it is missing. The modules are written for sdk by the Dagger module at
// own, its directory, and tidy writes the go.mod and go.sum of one with none.
func Edits(ctx context.Context, t tree.Tree, sdk SDK, own string, tidy Tidy) (tree.Edits, error) {
	records, err := t.Glob(ctx, "**/"+record.File)
	if err != nil {
		return nil, fmt.Errorf("find %s files: %w", record.File, err)
	}

	var edits tree.Edits

	for _, file := range records {
		r, err := ReadRecord(ctx, t, file)
		if err != nil {
			return nil, err
		}

		module, err := FromRecord(r, RecordProject(file), sdk)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}

		if module.Dir != path.Dir(file) {
			return nil, fmt.Errorf("%s records a module that belongs in %s", file, module.Dir)
		}

		if module.Writer, err = filepath.Rel(module.Project, own); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}

		written, err := owned(module, r)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}

		edits = append(edits, written...)

		if edits, err = withStart(ctx, t, edits, module, tidy); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
	}

	return edits, nil
}

// Tidy returns the edits that write the go.mod of the new module at dir, from
// mod, its first contents, and the go.sum, if it needs one, as go mod tidy
// leaves them in the workspace with edits made.
type Tidy func(ctx context.Context, edits tree.Edits, dir, mod string) (tree.Edits, error)

// withStart returns edits with those that write what m, a tool module, starts
// from, where t lacks it: its dagger-module.toml, its go.mod and go.sum, by tidy,
// and its project's README, which says what the tool is, where it comes from and
// how the module installs it, with the markers of its generated sections.
func withStart(
	ctx context.Context, t tree.Tree, edits tree.Edits, m *Tool, tidy Tidy,
) (tree.Edits, error) {
	for _, start := range []struct{ file, template string }{
		{path.Join(m.Dir, ModuleManifest), "dagger-module.toml.tmpl"},
		{path.Join(m.Dir, goModFile), "go.mod.tmpl"},
		{path.Join(m.Dir, ProjectReadme), "README.md.tmpl"},
	} {
		// Two modules of one project share its README, which the first writes.
		exists, err := t.Exists(ctx, start.file)
		if err != nil {
			return nil, err
		}

		if exists || slices.ContainsFunc(edits, func(e tree.Edit) bool {
			return e.Path == start.file
		}) {
			continue
		}

		contents, err := Render(start.template, m)
		if err != nil {
			return nil, err
		}

		if path.Base(start.file) != goModFile {
			edits = append(edits, tree.Write(start.file, contents))

			continue
		}

		tidied, err := tidy(ctx, edits, m.Dir, contents)
		if err != nil {
			return nil, err
		}

		edits = append(edits, tidied...)
	}

	return edits, nil
}

// subcommandTemplates are the files the templates write for a CLI with
// subcommands, by the template that writes each. A flag CLI has none of them.
var subcommandTemplates = map[string]string{
	"command.go":  "command.go.tmpl",
	"bindings.go": "bindings.go.tmpl",
}

// BindingsFile is what a module's bindings generator writes: one method per
// subcommand.
const BindingsFile = "commands.gen.go"

// VersionFile is what a flag CLI module's version generator writes: the
// arguments its CLI prints its version with.
const VersionFile = "version.json"

// owned returns the edits to the files of t's module that its templates own for
// good, which Tools writes again whenever they change: the Go sources,
// .gitignore, the record r of how the module was written, and a .gitattributes
// naming them all. They remove what a module of t's framework does not have.
func owned(t *Tool, r *record.Record) (tree.Edits, error) {
	templates := map[string]string{
		".gitignore": "gitignore.tmpl",
		"main.go":    "main.go.tmpl",
	}
	// Only a flag CLI has a Check, which runs its version first.
	absent := []string{VersionFile}

	if t.Framework == record.Flag {
		templates["main.go"] = "flag.go.tmpl"
		// A flag CLI has no subcommands, so none of what binds them.
		absent = append(slices.Collect(maps.Keys(subcommandTemplates)), BindingsFile)
	} else {
		maps.Copy(templates, subcommandTemplates)
	}

	var edits tree.Edits

	for _, out := range slices.Sorted(maps.Keys(templates)) {
		contents, err := Render(templates[out], t)
		if err != nil {
			return nil, err
		}

		edits = append(edits, tree.Write(path.Join(t.Dir, out), contents))
	}

	rec, err := record.Marshal(r)
	if err != nil {
		return nil, err
	}

	// Not the record: a person writes it, and Tools only lays it out.
	files := append(slices.Collect(maps.Keys(templates)), AttributesFile)
	edits = append(edits,
		tree.Write(path.Join(t.Dir, record.File), record.Header+rec),
		tree.Write(path.Join(t.Dir, AttributesFile), attributes(files)))

	slices.Sort(absent)

	for _, file := range absent {
		edits = append(edits, tree.Remove(path.Join(t.Dir, file)))
	}

	return edits, nil
}

// AttributesFile is the .gitattributes Tools writes into a module.
const AttributesFile = model.Attributes

// generatedAttribute is the established attribute for a file a generator
// writes. Which generator writes it stays in that generator's declaration.
const generatedAttribute = "linguist-generated=true"

// mergeAttribute names the merge driver that keeps the upstream copy of a
// generated file during a rebase, since regenerating writes it again. The
// root .gitattributes says how a clone defines it.
const mergeAttribute = "merge=generated"

// attributes returns a module's .gitattributes, which marks files, the ones
// Tools writes, as generated: so a reviewer can tell them from the
// module's hand-written files, with git check-attr, and know an edit to one
// belongs in its template.
func attributes(files []string) string {
	var b strings.Builder
	b.WriteString("# generate/tools writes these files, from its templates and\n" +
		"# tool.yaml; its stale check fails when one drifts. Edit the templates.\n")

	for _, f := range slices.Sorted(slices.Values(files)) {
		b.WriteString("/" + f + " " + generatedAttribute + " " + mergeAttribute + "\n")
	}

	return b.String()
}
