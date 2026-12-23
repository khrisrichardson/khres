// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"
	record "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"

	// Registers goPackages, which toolsFiles reads.
	_ "github.com/khrisrichardson/khres/modules/golang/go/pkg/module"

	"dagger.io/dagger/core"

	"dagger/generate/internal/dagger"
)

// recordOf returns how t was written, from Tool's arguments, its install
// form named when it was asked for by name.
func recordOf(t *tool, pkg, name string, named bool) *record.Record {
	r := &record.Record{CLI: record.CLI{
		Repo: strings.TrimPrefix(t.Repo, "https://"), Pkg: pkg, Name: name, About: t.About,
		Env: t.Env, Files: t.Files, Flags: t.FlagTypes,
	}}
	r.Install.Named = named

	switch t.Framework {
	case frameworkFlag:
		r.Framework.Flag = &record.FlagCLI{
			Args: t.Args, GoRuntime: t.GoRuntime, SilentWhenClean: t.SilentWhenClean,
			ExitCodes: record.ExitCodes{
				Findings: t.FindingsExitCodes, Documentation: t.FindingsExitCodesDocumentation,
			},
		}
	case frameworkKingpin:
		r.Framework.Kingpin = &record.Subcommands{Depth: t.Depth}
	default:
		r.Framework.Cobra = &record.Subcommands{Depth: t.Depth}
	}

	switch t.Install {
	case installSource:
		r.Install.Source = &record.SourceInstall{
			Module: t.Module, Main: t.Pkg, Branch: t.Branch,
			Requires: t.Requires, Floors: t.Floors,
		}
	case installWolfi:
		r.Install.Wolfi = &record.WolfiInstall{Apk: t.Apk, BinPath: t.BinPath}
	case installNpm:
		r.Install.Npm = &record.NpmInstall{Package: t.Npm}
	default:
		r.Install.Release = &struct{}{}
	}

	return r
}

// flagTypesRead fails when flags set types for a CLI of framework whose
// generator does not read them yet, only Cobra's: they would be ignored.
func flagTypesRead(framework string, flags []record.FlagType) error {
	if len(flags) > 0 && framework != frameworkCobra {
		return fmt.Errorf("flags' types are read only for a Cobra CLI so far, not %s", framework)
	}

	return nil
}

// recordProject returns the directory of the project whose module records
// itself in file: Tool writes a module at cmd/<name> of its project's
// directory.
func recordProject(file string) string {
	return path.Dir(path.Dir(path.Dir(file)))
}

// fromRecord returns the tool module r records, all but its pinned versions,
// which env.yaml holds and the pin transformers keep, in the project whose
// directory is project.
func fromRecord(r *record.Record, project string) (*tool, error) {
	framework, err := r.Framework.Name()
	if err != nil {
		return nil, err
	}

	install, err := r.Install.Name()
	if err != nil {
		return nil, err
	}

	t, err := describe(r.CLI.Repo, r.CLI.Pkg, r.CLI.Name, project)
	if err != nil {
		return nil, err
	}

	t.About, t.Env, t.Files = r.CLI.About, r.CLI.Env, r.CLI.Files

	err = errors.Join(record.ValidFlagTypes(r.CLI.Flags), flagTypesRead(framework, r.CLI.Flags))
	if err != nil {
		return nil, err
	}

	t.FlagTypes = r.CLI.Flags

	t.Framework, t.Install = framework, install
	switch {
	case r.Framework.Flag != nil:
		f := r.Framework.Flag

		err = f.Valid()
		if err != nil {
			return nil, err
		}

		t.Args, t.GoRuntime, t.SilentWhenClean = f.Args, f.GoRuntime, f.SilentWhenClean
		t.FindingsExitCodes = f.ExitCodes.Findings
		t.FindingsExitCodesDocumentation = f.ExitCodes.Documentation
	case r.Framework.Cobra != nil:
		t.Depth = r.Framework.Cobra.Depth
	default:
		t.Depth = r.Framework.Kingpin.Depth
	}

	if t.Generator, err = frameworkGenerator(t.Framework, t.Depth, t.SilentWhenClean); err != nil {
		return nil, err
	}

	if t.Go, t.SDK, err = sdk(); err != nil {
		return nil, err
	}

	switch {
	case r.Install.Source != nil:
		s := r.Install.Source
		t.Module, t.Pkg, t.Branch = s.Module, s.Main, s.Branch
		t.Requires, t.Floors = s.Requires, s.Floors
	case r.Install.Wolfi != nil:
		w := r.Install.Wolfi
		t.Apk, t.BinPath = w.Apk, w.BinPath
	case r.Install.Npm != nil:
		t.Npm, t.Bin = r.Install.Npm.Package, npmBin(r.Install.Npm.Package)
	default:
		t.Release = releaseOf(t)
	}

	return t, nil
}

// goPackages stands for the workspace's Go modules, each read as loading its
// packages reads it: its Go files, go.mod and go.sum, what they embed, and
// the modules its go.mod replaces with a directory. The Go module package
// registers it, and finds what it holds.
const goPackages = "go:module-packages"

// toolsFiles is what Tools reads, each module's record and, to tidy a
// new module, the Go packages it builds with, and writes: the files the
// templates own, beside each record; the record's layout, as it marshals the
// record again, whose install form Installs owns; those a new module starts
// from, which others own once written; and the bindings generator's output in
// a flag CLI, which has none, and the version generator's in any other, which
// has no Check to probe for, so it removes them.
var toolsFiles = declaration.Files{
	Inputs: []string{goPackages},
	Outputs: []declaration.Output{
		{
			Kind: declaration.Exclusive, Beside: "**/" + record.File,
			Paths: []string{
				attributesFile, ".gitignore", "main.go", "command.go", "bindings.go",
			},
		},
		{
			Kind: declaration.Shared, Beside: "**/" + record.File,
			Paths: []string{record.File}, Part: declaration.Layout(),
		},
		{
			Kind: declaration.Shared, Beside: "**/" + record.File,
			Paths: []string{bindingsFile, versionFile}, Part: declaration.Cleanup(),
		},
		{
			Kind: declaration.Shared, Beside: "**/" + record.File,
			Paths: []string{moduleManifest, goModFile, "go.sum", projectReadme},
			Part:  declaration.Seed(),
		},
	},
}

// moduleManifest is a Dagger module's manifest, which go-sdk/generate fills in
// once Tools has written it.
const moduleManifest = "dagger-module.toml"

// projectReadme is the README of a tool module's project, relative to its
// module's directory.
const projectReadme = "../../README.md"

// Tools writes each tool module from its tool.yaml and the current templates.
//
// Tool records each module in tool.yaml, so a change to the templates
// reaches every module written from them, not only the next one. It rewrites
// the files the templates own: the Go sources, .gitignore, and a
// .gitattributes that marks each of them linguist-generated. A
// new module also gets what it starts from, which others own once written: a
// dagger-module.toml, which the SDK fills in; a go.mod and go.sum, tidied, which
// dependency updates move; and, for a project without one, a README saying what
// the tool is and how the module installs it. It leaves alone env.yaml, which
// Tool writes and the pin transformers keep current, and an npm CLI's
// package.json and package-lock.json, which its module's Lock writes, and
// overrides.json, which its Overrides writes. Its stale check fails when a
// module has drifted from its templates.
// +generate
func (*Generate) Tools(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, toolsFiles, &cs, &err)

	src, err := directory.Resolved(ctx, ws, toolsFiles)
	if err != nil {
		return nil, err
	}

	records, err := src.Glob(ctx, "**/"+record.File)
	if err != nil {
		return nil, fmt.Errorf("find %s files: %w", record.File, err)
	}

	out := src
	for _, file := range records {
		r, err := readRecord(ctx, src, file)
		if err != nil {
			return nil, err
		}

		t, err := fromRecord(r, recordProject(file))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}

		if t.Dir != path.Dir(file) {
			return nil, fmt.Errorf("%s records a module that belongs in %s", file, t.Dir)
		}

		dir, err := owned(t, r)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}

		out = out.WithDirectory(t.Dir, dir)
		if t.Framework == frameworkFlag {
			// A flag CLI has no subcommands, so none of what binds them.
			out = out.WithoutFiles(subcommandFiles(t.Dir))
		} else {
			// Only a flag CLI has a Check, which runs its version first.
			out = out.WithoutFile(path.Join(t.Dir, versionFile))
		}

		if out, err = withStart(ctx, out, t); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
	}

	return out.Changes(src), nil
}

// withStart returns src with what t's module starts from, where it is missing:
// its dagger-module.toml, its go.mod and go.sum, and its project's README.
func withStart(
	ctx context.Context, src *dagger.Directory, t *tool,
) (*dagger.Directory, error) {
	has := func(file string) (bool, error) { return src.Exists(ctx, path.Join(t.Dir, file)) }

	ok, err := has(moduleManifest)
	if err != nil {
		return nil, err
	}

	if !ok {
		var contents string
		if contents, err = render("dagger-module.toml.tmpl", t); err != nil {
			return nil, err
		}

		src = src.WithNewFile(path.Join(t.Dir, moduleManifest), contents)
	}

	if ok, err = has(goModFile); err != nil {
		return nil, err
	}

	if !ok {
		dir, err := withModule(ctx, src, src.Directory(t.Dir), t)
		if err != nil {
			return nil, err
		}

		src = src.WithDirectory(t.Dir, dir)
	}

	return withReadme(ctx, src, t)
}

// subcommandTemplates are the files the templates write for a CLI with
// subcommands, by the template that writes each. A flag CLI has none of them.
var subcommandTemplates = map[string]string{
	"command.go":  "command.go.tmpl",
	"bindings.go": "bindings.go.tmpl",
}

// bindingsFile is what a module's bindings generator writes: one method per
// subcommand.
const bindingsFile = "commands.gen.go"

// versionFile is what a flag CLI module's version generator writes: the
// arguments its CLI prints its version with.
const versionFile = "version.json"

// subcommandFiles are the files in dir that bind a CLI's subcommands: those the
// templates write for a framework that has them, and the bindings generator's
// output.
func subcommandFiles(dir string) []string {
	files := make([]string, 0, 1+len(subcommandTemplates))

	files = append(files, path.Join(dir, bindingsFile))
	for file := range subcommandTemplates {
		files = append(files, path.Join(dir, file))
	}

	slices.Sort(files)

	return files
}

// readRecord returns the record a tool.yaml at file in src holds.
func readRecord(ctx context.Context, src *dagger.Directory, file string) (*record.Record, error) {
	contents, err := src.File(file).Contents(ctx)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", file, err)
	}

	r, err := record.Parse(contents)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}

	return r, nil
}

// owned returns the files of t's module that its templates own for good, which
// Tools writes again whenever they change: the Go sources, .gitignore, the
// record r of how the module was written, and a .gitattributes naming them all.
func owned(t *tool, r *record.Record) (*dagger.Directory, error) {
	templates := map[string]string{
		".gitignore": "gitignore.tmpl",
		"main.go":    "main.go.tmpl",
	}
	if t.Framework == frameworkFlag {
		templates["main.go"] = "flag.go.tmpl"
	} else {
		maps.Copy(templates, subcommandTemplates)
	}

	dir := core.NewDirectory()

	for out, name := range templates {
		contents, err := render(name, t)
		if err != nil {
			return nil, err
		}

		dir = dir.WithNewFile(out, contents)
	}

	rec, err := record.Marshal(r)
	if err != nil {
		return nil, err
	}

	files := append(slices.Collect(maps.Keys(templates)), record.File, attributesFile)

	return dir.
		WithNewFile(record.File, record.Header+rec).
		WithNewFile(attributesFile, attributes(files)), nil
}

// attributesFile is the .gitattributes Tools writes into a module.
const attributesFile = declaration.Attributes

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
