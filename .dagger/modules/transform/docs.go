// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/function"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/skip"
	mdtable "github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/markdown/table"
	gomodule "github.com/khrisrichardson/khres/modules/golang/go/pkg/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	attributesdirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/attributes/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/region"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/pkg/project"

	"dagger/transform/internal/dagger"
	"dagger/transform/internal/dagger/clients/prettier"
	vulnvalidate "dagger/transform/internal/dagger/clients/vuln-validate"
)

// tabled are the files whose reference tables Docs writes: every README, and
// the documents of docs, such as gaps.md.
var tabled = []string{"**/README.md", "docs/*.md"}

// docsFiles is what Docs reads, which is whatever its tables describe, the
// modules' functions among them, and what it writes: the tables of every
// file of tabled, and the layout of each that holds one, which Prettier lays
// out as prettier-transform/format does.
var docsFiles = declaration.Files{
	Inputs:        declaration.AllFiles,
	DaggerModules: true,
	Outputs: []declaration.Output{
		{
			Kind: declaration.Shared, Paths: tabled, Part: declaration.Regions(
				"decisions", "dependencies", "fields", "fuzz", "library", "modules", "order", "pins",
				"plaingo", "projects", "running", "sharedfields", "sources", "transformers",
				"versions", "vulnerabilities",
			),
		},
		{Kind: declaration.Shared, Paths: tabled, Part: declaration.Layout()},
	},
}

// daggers are the tables dagger-generate/docs writes, in the same files.
var daggers = []string{"checks", "generators"}

// Docs writes the READMEs' reference tables from the code and the accepted list.
//
// The accepted
// vulnerabilities from vuln-validate, which reads the OpenVEX documents, and
// the projects from the layout: each one's modules, and its KRM function, by
// name.
// A project's README holds a modules table: each module, with what the
// summary of its package doc says it is; a running table: the commands that
// run the project, and the packages it pins, each named by its marker, with what
// moves it, which its setter says; and, for a project with Go packages others
// import, a library table: each package, with what the summary of its package
// doc says it does. Docs writes only between the markers a README holds, and adds
// none: validate/layout fails when a project's README lacks a section it can
// fill.
//
// Each row is the first line of a function's doc comment, the summary Dagger
// shows in dagger check -l and dagger generate -l, so the tables cannot drift
// from the code. A README, or a document of docs, holds a table by its name,
// between <!-- BEGIN name --> and <!-- END name --> markers, so a table goes
// where its reader is, with its links relative to that file, and Prettier lays
// out the result. Each row links to the module or the function it names,
// found with go/ast, and the longest tables are folded in a <details> element
// that counts their rows. Its stale check fails when a committed table no
// longer matches.
//
// A module's tables list every function of it, whatever this workspace's
// dagger.toml skips: a module's documentation is the module's, not one
// workspace's choice of what to run.
// +generate
func (*Transform) Docs(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, docsFiles, &cs, &err)

	source := docsFiles.Source(ws)

	var files []string

	for _, pattern := range tabled {
		found, err := attributesdirectory.Authored(ctx, source, pattern)
		if err != nil {
			return nil, err
		}

		files = append(files, found...)
	}

	skipped, skippedErr := skip.Skipped(ctx, docsFiles.Workspace(ws))
	if skippedErr != nil {
		return nil, skippedErr
	}

	t := &tables{artifacts: docsFiles.Artifacts(ws), skipped: skipped, source: source}
	written := source

	var changed []string

	for _, file := range files {
		contents, out, err := t.write(ctx, file)
		if err != nil {
			return nil, err
		}

		if out != contents {
			written = written.WithNewFile(file, out)
		}

		if len(region.Names(out)) > 0 {
			changed = append(changed, file)
		}
	}

	if len(changed) == 0 {
		return source.Changes(source), nil
	}
	// Prettier lays out only the READMEs with tables: the other Markdown files
	// are prettier-transform/format's, whose stale check reports them.
	written = written.WithChanges(prettier.New(prettier.PrettierOpts{
		Source: written, Args: append([]string{"--write"}, changed...),
	}).Changes())

	return written.Changes(source), nil
}

// tables builds each reference table once, however many READMEs hold it.
type tables struct {
	// artifacts are the workspace's modules' functions, but those its
	// configuration skips, which skipped holds.
	artifacts *dagger.Artifacts
	skipped   []skip.Function
	source    *dagger.Directory
	// built are the tables built, by name and directory.
	built onceBy[string, string]
	// functionsOf are the checks and the generators, by directive.
	functionsOf onceBy[string, []function.Function]
	// modules are the names of each project's modules, by its directory.
	modules once[map[string][]string]
	// functions are the KRM functions, in the order they run.
	functions once[[]pinTransformer]
	// transformers are the pin transformers, in the order transform/pins runs them.
	transformers once[[]pinTransformer]
	// dirs are the workspace's modules' directories, by module name.
	dirs once[map[string]string]
	// declarations finds where each module's functions are declared.
	declarations once[*function.Declarations]
	// pins are every pin of the workspace.
	pins once[[]khrespins.Pin]
	// marked are every marked pin of the workspace.
	marked once[[]markedPin]
	// branches are the setters whose pin follows a branch.
	branches once[map[string]bool]
	// owners are the pin transformers that pin each setter, by setter.
	owners once[map[string]string]
	// fields are the rows of each pin transformer's fields table, by its
	// project's directory.
	fields once[map[string][]string]
	// goMods are the workspace's Go modules.
	goMods once[[]gomodule.GoModule]
	// daggerReach is whether each package of a Go module depends on Dagger's
	// code, by the module's directory.
	daggerReach onceBy[string, map[string]bool]
}

// functionIn returns the KRM function whose module is the project in dir, as
// the kustomize module finds it, and whether there is one.
func (t *tables) functionIn(ctx context.Context, dir string) (pinTransformer, bool, error) {
	transformers, err := t.krmFunctions(ctx)
	if err != nil {
		return pinTransformer{}, false, err
	}

	i := slices.IndexFunc(transformers, func(f pinTransformer) bool {
		return path.Clean(f.root) == path.Clean(dir)
	})
	if i < 0 {
		return pinTransformer{}, false, nil
	}

	return transformers[i], true, nil
}

// write returns the README file as it is, and with every table it holds
// written.
func (t *tables) write(ctx context.Context, file string) (contents, written string, err error) {
	if contents, err = t.source.File(file).Contents(ctx); err != nil {
		return "", "", fmt.Errorf("read %s: %w", file, err)
	}

	written, err = region.Splice(contents, func(name string) (body string, ok bool, err error) {
		if slices.Contains(daggers, name) {
			return "", false, nil
		}

		body, err = t.table(ctx, name, path.Dir(file))

		return body, true, err
	})
	if err != nil {
		return "", "", fmt.Errorf("%s: %w", file, err)
	}

	return contents, written, nil
}

// pinsName is the name of the table of every pin.
const pinsName = "pins"

// table returns the table name, for a README in dir, folded when its spec
// counts it.
func (t *tables) table(ctx context.Context, name, dir string) (string, error) {
	specs := t.specs()

	spec, ok := specs[name]
	if !ok {
		return "", fmt.Errorf("no table is named %s; the tables are %s",
			name, strings.Join(slices.Sorted(maps.Keys(specs)), ", "))
	}

	table, err := t.build(ctx, name, spec.build, dir)
	if err != nil || spec.count == nil {
		return table, err
	}

	n, err := spec.count(ctx, dir, table)
	if err != nil {
		return "", err
	}

	return mdtable.Folded(table, fmt.Sprintf("%d %s", n, name)), nil
}

// build returns the table name, built by build, for a README in dir. A table's
// links lead from its README, so each is built once per directory.
func (t *tables) build(
	ctx context.Context, name string, build builder, dir string,
) (string, error) {
	return t.built.get(name+"@"+dir, func() (string, error) { return build(ctx, dir) })
}

// builder builds a table for a README in dir.
type builder func(ctx context.Context, dir string) (string, error)

// counter counts what a table built for a README in dir lists, for the summary
// it is folded under.
type counter func(ctx context.Context, dir, table string) (int, error)

// tableSpec is how a table is built, and, for one long enough to fold away, as
// Talos's release notes fold their commits, how what it lists is counted: it
// is shown in a <details> element whose summary gives that count. A table with
// no count stays open.
type tableSpec struct {
	build builder
	count counter
}

// anywhere returns a builder of a table whose links lead from no README, the
// same table for every directory.
func anywhere(build func(context.Context) (string, error)) builder {
	return func(ctx context.Context, _ string) (string, error) { return build(ctx) }
}

// byRows counts a table's rows: the projects, one to a row.
func byRows(_ context.Context, _, table string) (int, error) {
	n := -2 // its header and the line under it

	for line := range strings.Lines(table) {
		if strings.HasPrefix(line, "|") {
			n++
		}
	}

	return n, nil
}

// byEdges counts a dependency graph's arrows.
func byEdges(_ context.Context, _, table string) (int, error) {
	return edgeCount(table), nil
}

// specs returns each table by name: what builds it, and what counts it when
// it is folded.
func (t *tables) specs() map[string]tableSpec {
	return map[string]tableSpec{
		"projects":             {t.projectsTable, byRows},
		project.RunningSection: {build: t.runningTables},
		project.ModulesSection: {build: t.modulesTable},
		"fields":               {t.fieldsTable, byRows},
		"sharedfields":         {anywhere(t.sharedFieldsTable), byRows},
		pinsName:               {t.allPinsTable, byRows},
		"versions":             {build: anywhere(t.versionsList)},
		dependenciesName:       {anywhere(t.dependencyGraph), byEdges},
		"transformers":         {build: t.transformersList},
		"order":                {build: anywhere(t.orderGraph)},
		"decisions":            {build: t.decisionsList},
		"fuzz":                 {build: t.fuzzTable},
		project.LibrarySection: {build: t.libraryTable},
		"plaingo":              {build: t.plainGoTable},
		sourcesName:            {build: t.sourcesTable},
		"vulnerabilities": {build: anywhere(func(ctx context.Context) (string, error) {
			return vulnvalidate.New().Accepted(ctx, t.source)
		})},
	}
}

// of returns the workspace's functions with directive, skipped or not, read
// once.
func (t *tables) of(ctx context.Context, directive string) ([]function.Function, error) {
	return t.functionsOf.get(directive, func() ([]function.Function, error) {
		return function.Marked(ctx, t.artifacts, t.skipped, directive)
	})
}

// projectModules returns the names of each project's modules, by the
// project's directory, such as modules/sigstore/cosign, read once.
func (t *tables) projectModules(ctx context.Context) (map[string][]string, error) {
	return t.modules.get(func() (map[string][]string, error) { return t.readProjectModules(ctx) })
}

// readProjectModules reads what projectModules returns: the modules dagger.toml
// records, by the project each is in.
func (t *tables) readProjectModules(ctx context.Context) (map[string][]string, error) {
	dirs, err := t.moduleDirs(ctx)
	if err != nil {
		return nil, err
	}

	return project.Modules(dirs), nil
}

// projectsTable returns a Markdown table of the projects under modules/, each
// linked to its README from dir, the directory of the README that holds it,
// with what it holds: its modules, its KRM
// function, which the kustomize module finds, as it does to build and run them,
// and the Go packages of its library and its plain commands, each linked.
func (t *tables) projectsTable(ctx context.Context, dir string) (string, error) {
	dirs, err := t.source.Glob(ctx, project.Dir("*/*/"))
	if err != nil {
		return "", err
	}

	goFiles, err := t.source.Glob(ctx, project.Dir("*/*/"+project.GoFiles))
	if err != nil {
		return "", err
	}

	mains, err := t.source.Glob(ctx, project.Dir("*/*/"+commandGlob))
	if err != nil {
		return "", err
	}

	moduleDirs, err := t.moduleDirs(ctx)
	if err != nil {
		return "", err
	}

	byProject, err := t.projectModules(ctx)
	if err != nil {
		return "", err
	}

	var b strings.Builder
	b.WriteString("| Project | Holds |\n| :--- | :--- |\n")
	slices.Sort(dirs)

	for _, d := range dirs {
		root := strings.TrimSuffix(d, "/")

		names, err := t.moduleCells(ctx, dir, byProject[root])
		if err != nil {
			return "", err
		}

		name, _ := project.Of(root)

		krm, hasFunction, err := t.functionIn(ctx, root)
		if err != nil {
			return "", err
		}

		if hasFunction {
			names = append(names, "KRM function `"+krm.name+"`")
		}

		for _, part := range plainParts(root, goFiles, mains, moduleDirs, krm.main) {
			l, linkErr := mdtable.Link(dir, "`"+strings.TrimPrefix(part, root+"/")+"`", part, 0)
			if linkErr != nil {
				return "", linkErr
			}

			names = append(names, l)
		}

		link, relErr := filepath.Rel(dir, root)
		if relErr != nil {
			return "", relErr
		}

		fmt.Fprintf(&b, "| [`%s`](%s) | %s |\n", name, filepath.ToSlash(link), strings.Join(names, ", "))
	}

	return b.String(), nil
}

// moduleCells returns modules, each linked from a README in dir to its
// directory.
func (t *tables) moduleCells(
	ctx context.Context, dir string, modules []string,
) ([]string, error) {
	cells := make([]string, 0, len(modules))
	for _, m := range modules {
		cell, err := t.moduleLink(ctx, dir, "`"+m+"`", m)
		if err != nil {
			return nil, err
		}

		cells = append(cells, cell)
	}

	return cells, nil
}

// commandGlob is the pattern of the main files of a project's commands, from
// its directory.
const commandGlob = "cmd/*/main.go"

// plainParts returns the directories of what the project in root holds
// besides its modules and its KRM function: the Go packages of its library,
// found among goFiles, then its plain commands, the directories of mains that
// neither hold a module of moduleDirs, as kustomize's cmd/transform holds one
// in .dagger, nor lie in one, nor are krm, its KRM function's main
// package's directory, empty when it has none.
func plainParts(
	root string, goFiles, mains []string, moduleDirs map[string]string, krm string,
) []string {
	inProject := func(f string) bool { return strings.HasPrefix(f, root+"/") }

	var files []string

	for _, f := range goFiles {
		if inProject(f) {
			files = append(files, f)
		}
	}

	parts := project.Library(root, files)
	modules := slices.Collect(maps.Values(moduleDirs))

	var commands []string

	for _, f := range mains {
		d := path.Dir(f)

		module := slices.ContainsFunc(modules, func(m string) bool {
			return m == d || strings.HasPrefix(m, d+"/") || strings.HasPrefix(d, m+"/")
		})
		if !inProject(f) || module || d == krm {
			continue
		}

		commands = append(commands, d)
	}

	slices.Sort(commands)

	return append(parts, commands...)
}

// runnable returns what of the project in dir runs: its modules, and its KRM
// function, when it has one.
func (t *tables) runnable(
	ctx context.Context, dir string,
) (modules []string, krm pinTransformer, hasFunction bool, err error) {
	byProject, err := t.projectModules(ctx)
	if err != nil {
		return nil, pinTransformer{}, false, err
	}

	krm, hasFunction, err = t.functionIn(ctx, dir)
	if err != nil {
		return nil, pinTransformer{}, false, err
	}

	return byProject[dir], krm, hasFunction, nil
}

// runningTables returns two Markdown tables for the project in dir: the
// commands that run its modules and its KRM function, with the summaries Dagger
// shows for them, and the pins it installs from, with where each one comes from.
func (t *tables) runningTables(ctx context.Context, dir string) (string, error) {
	modules, krm, hasFunction, err := t.runnable(ctx, dir)
	if err != nil {
		return "", err
	}

	if len(modules) == 0 && !hasFunction {
		return "", errors.New("a running table outside a project with modules or a " +
			"KRM function: remove its BEGIN and END running markers")
	}

	var b strings.Builder
	b.WriteString("| Command | What it does |\n| :--- | :--- |\n")

	if hasFunction {
		call := "dagger call kustomize function --name=" + krm.module
		fmt.Fprintf(&b, "| `%s changes --source=.` | runs the KRM function on the workspace, "+
			"and asks before applying its changes |\n", call)
		fmt.Fprintf(&b, "| `%s digest` | prints the digest of the function's image, "+
			"which its reproducible build fixes |\n", call)
	}

	for _, m := range modules {
		command, linkErr := t.moduleLink(ctx, dir, "`dagger call "+m+" --help`", m)
		if linkErr != nil {
			return "", linkErr
		}

		fmt.Fprintf(&b, "| %s | lists the functions of `%s` |\n", command, m)

		if rowErr := t.serviceRow(ctx, &b, dir, m); rowErr != nil {
			return "", rowErr
		}
	}

	if rowsErr := t.functionRows(ctx, &b, dir, modules); rowsErr != nil {
		return "", rowsErr
	}

	pins, err := t.pinsTable(ctx, dir)
	if err != nil {
		return "", err
	}

	if pins != "" {
		b.WriteString("\n" + pins)
	}

	return b.String(), nil
}

// serviceRow writes to b, when the module m is a service, the command that
// runs it on its own, linked to its Service method from a README in dir.
func (t *tables) serviceRow(ctx context.Context, b *strings.Builder, dir, m string) error {
	dirs, err := t.moduleDirs(ctx)
	if err != nil {
		return err
	}

	source, ok := dirs[m]
	if !ok {
		return fmt.Errorf("module %s is not in dagger.toml", m)
	}

	line, ok, err := t.serviceLine(ctx, m, source)
	if err != nil || !ok {
		return err
	}

	command, err := mdtable.Link(
		dir, "`dagger call "+m+" service up`", path.Join(source, "main.go"), line)
	if err != nil {
		return err
	}

	fmt.Fprintf(b, "| %s | runs `%s` on its own, reachable from the host on the ports it "+
		"exposes |\n", command, m)

	return nil
}

// functionRows writes to b a row for each check and generator of modules, the
// modules of the project in dir, linked to where it is declared. A generator's
// own stale check is left out: the generator's row stands for it.
func (t *tables) functionRows(
	ctx context.Context, b *strings.Builder, dir string, modules []string,
) error {
	for _, kind := range []struct{ directive, command string }{
		{function.Check, "dagger check %s"},
		{function.Generate, "dagger generate --generator=%s -y"},
	} {
		found, ofErr := t.of(ctx, kind.directive)
		if ofErr != nil {
			return ofErr
		}

		for _, e := range found {
			if !slices.Contains(modules, e.Module()) || strings.HasSuffix(e.Name, function.StaleSuffix) {
				continue
			}

			command, linkErr := t.linked(ctx, dir, "`"+fmt.Sprintf(kind.command, e.Name)+"`", e.Name)
			if linkErr != nil {
				return linkErr
			}

			does, predErr := predicate(e)
			if predErr != nil {
				return predErr
			}

			fmt.Fprintf(b, "| %s | %s |\n", command, does)
		}
	}

	return nil
}

// predicate returns e's summary without the function's name it starts with,
// as Go doc comments do: "Images fails when a ..." gives "fails when a ...".
// daggerdoc holds every summary to that form.
func predicate(e function.Function) (string, error) {
	s := strings.TrimSuffix(e.Summary, ".")
	first, rest, ok := strings.Cut(s, " ")

	name := e.Name[strings.LastIndex(e.Name, "/")+1:]
	if ok && strings.EqualFold(first, strings.ReplaceAll(name, "-", "")) {
		return rest, nil
	}

	return "", fmt.Errorf("the summary of %s does not start with its name: %q", e.Name, e.Summary)
}

// pinsTable returns a Markdown table of the marked pins the modules in dir
// hold, one row per package at one version, or "" when they have none.
func (t *tables) pinsTable(ctx context.Context, dir string) (string, error) {
	all, err := t.markedPins(ctx)
	if err != nil {
		return "", err
	}

	var pins []markedPin

	for i := range all {
		if rel, relErr := filepath.Rel(dir, all[i].File); relErr == nil && filepath.IsLocal(rel) {
			pins = append(pins, all[i])
		}
	}

	if len(pins) == 0 {
		return "", nil
	}

	sources, err := t.pinSources(ctx)
	if err != nil {
		return "", err
	}

	rows, err := sources.rows(dir, pins)
	if err != nil {
		return "", err
	}

	var b strings.Builder
	b.WriteString("| Package | Pinned by | Verified by | Value |\n| :--- | :--- | :--- | :--- |\n")

	for i := range rows {
		r := &rows[i]
		fmt.Fprintf(&b, "| %#q | %s | %s | %#q |\n", r.purl, r.from, r.verified, r.value)
	}

	return b.String(), nil
}

// source says what pins setter: the pin transformer of owners that pins it, or
// the generator that derives it from a file of the workspace.
func source(setter string, owners map[string]string) string {
	if file, ok := khrespins.SetterFile(setter); ok {
		return "derived from `" + file + "`"
	}

	return "`" + owners[setter] + "`"
}
