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
	"regexp"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/skip"
	gomodule "github.com/khrisrichardson/khres/modules/golang/go/pkg/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	attributesdirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/attributes/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"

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
// out as transform/format does.
var docsFiles = declaration.Files{
	Inputs:        declaration.AllFiles,
	DaggerModules: true,
	Outputs: []declaration.Output{
		{Kind: declaration.Shared, Paths: tabled, Part: declaration.Regions()},
		{Kind: declaration.Shared, Paths: tabled, Part: declaration.Layout()},
	},
}

// marker finds the name of each table a README holds, by its BEGIN marker.
var marker = regexp.MustCompile(`<!-- BEGIN ([a-z]+) -->`)

// Docs writes the READMEs' reference tables from the code and the accepted list.
//
// The checks and generators come from the modules, the accepted
// vulnerabilities from vuln-validate, which reads the OpenVEX documents, and
// the projects from the layout: each one's modules, and its KRM function, by
// name.
// A project's README holds a modules table: each module, with what the
// summary of its package doc says it is; a running table: the commands that
// run the project, and the pins it installs from, with where each comes from,
// read from the form of its setter; and, for a project with Go packages others
// import, a library table: each package, with what the summary of its package
// doc says it does. Docs writes only between the markers a README holds, and adds
// none: transform/layout fails when a project's README lacks a section it can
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

		if marker.MatchString(out) {
			changed = append(changed, file)
		}
	}

	if len(changed) == 0 {
		return source.Changes(source), nil
	}
	// Prettier lays out only the READMEs with tables: the other Markdown files
	// are transform/format's, whose stale check reports them.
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
	// entries are the checks and the generators, by directive.
	entries onceBy[string, []entry]
	// modules are the names of each project's modules, by its directory.
	modules once[map[string][]string]
	// functions are the KRM functions, in the order they run.
	functions once[[]pinTransformer]
	// transformers are the pin transformers, in the order transform/pins runs them.
	transformers once[[]pinTransformer]
	// dirs are the workspace's modules' directories, by module name.
	dirs once[map[string]string]
	// decls are where each module's methods are declared, by its directory.
	decls onceBy[string, map[string][]functionLocation]
	// pins are every pin of the workspace.
	pins once[[]khrespins.Pin]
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

	written = contents

	for _, m := range marker.FindAllStringSubmatch(written, -1) {
		table, tableErr := t.table(ctx, m[1], path.Dir(file))
		if tableErr != nil {
			return "", "", fmt.Errorf("%s: %w", file, tableErr)
		}

		if written, err = replaceBetween(written, m[1], table); err != nil {
			return "", "", fmt.Errorf("%s: %w", file, err)
		}
	}

	return contents, written, nil
}

// The directives Dagger marks checks and generators with.
const (
	checkDirective    = "check"
	generateDirective = "generate"
)

// staleSuffix ends the name of a generator's stale check, which Dagger lists
// below the generator.
const staleSuffix = "/stale"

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

	return collapse(table, fmt.Sprintf("%d %s", n, name)), nil
}

// rows returns the number of rows of table, a Markdown table, under its header.
func rows(table string) int {
	n := -2 // its header and the line under it

	for line := range strings.Lines(table) {
		if strings.HasPrefix(line, "|") {
			n++
		}
	}

	return n
}

// collapse returns table in a <details> element whose summary is summary.
func collapse(table, summary string) string {
	return "<details><summary>" + summary + "</summary>\n\n" + table + "\n</details>\n"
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
	return rows(table), nil
}

// byEdges counts a dependency graph's arrows.
func byEdges(_ context.Context, _, table string) (int, error) {
	return edgeCount(table), nil
}

// byDirective counts the functions marked directive as Dagger lists them,
// though one row stands for every generator's stale check, and one for every
// bindings generator.
func (t *tables) byDirective(directive string) counter {
	return func(ctx context.Context, dir, _ string) (int, error) {
		found, err := t.in(ctx, dir, directive)

		return len(found), err
	}
}

// specs returns each table by name: what builds it, and what counts it when
// it is folded.
func (t *tables) specs() map[string]tableSpec {
	return map[string]tableSpec{
		"projects":       {t.projectsTable, byRows},
		"running":        {build: t.runningTables},
		"modules":        {build: t.modulesTable},
		"fields":         {t.fieldsTable, byRows},
		"sharedfields":   {anywhere(t.sharedFieldsTable), byRows},
		pinsName:         {t.allPinsTable, byRows},
		"versions":       {build: anywhere(t.versionsList)},
		dependenciesName: {anywhere(t.dependencyGraph), byEdges},
		"transformers":   {build: t.transformersList},
		"order":          {build: anywhere(t.orderGraph)},
		"decisions":      {build: t.decisionsList},
		"checks":         {t.checksTable, t.byDirective(checkDirective)},
		"generators":     {t.generatorsTable, t.byDirective(generateDirective)},
		"fuzz":           {build: t.fuzzTable},
		"library":        {build: t.libraryTable},
		"plaingo":        {build: t.plainGoTable},
		sourcesName:      {build: t.sourcesTable},
		"vulnerabilities": {build: anywhere(func(ctx context.Context) (string, error) {
			return vulnvalidate.New().Accepted(ctx, t.source)
		})},
	}
}

// entry is one check or generator: its name and its summary.
type entry struct {
	name    string
	summary string
}

// of returns the workspace's functions with directive, skipped or not, read
// once.
func (t *tables) of(ctx context.Context, directive string) ([]entry, error) {
	return t.entries.get(directive, func() ([]entry, error) {
		listed, err := entries(ctx, t.artifacts, directive)
		if err != nil {
			return nil, err
		}

		return withSkipped(listed, t.skipped, directive), nil
	})
}

// withSkipped returns listed, the functions with directive that Dagger lists,
// with each function of skipped that the workspace skips whole for that
// directive's action, sorted by name. A check or a generator directive names
// its action, as check.skip and generate.skip do. A skip of a path below a
// function, such as a generator's stale check, leaves the function listed. A
// generator skipped whole is skipped with its stale check, which the checks
// then list too.
func withSkipped(listed []entry, skipped []skip.Function, directive string) []entry {
	out := slices.Clone(listed)

	for _, f := range skipped {
		if strings.Contains(f.Name, "/") {
			continue
		}

		name := f.Module + "/" + f.Name

		switch {
		case f.Action == directive:
			summary, _, _ := strings.Cut(strings.TrimSpace(f.Description), "\n")
			out = append(out, entry{name: name, summary: summary})
		case f.Action == generateDirective && directive == checkDirective:
			out = append(out, entry{name: name + staleSuffix})
		}
	}

	slices.SortFunc(out, func(a, b entry) int { return strings.Compare(a.name, b.name) })

	return slices.CompactFunc(out, func(a, b entry) bool { return a.name == b.name })
}

// in returns the functions with directive of the modules in dir, or of every
// module at the workspace root.
func (t *tables) in(ctx context.Context, dir, directive string) ([]entry, error) {
	all, err := t.of(ctx, directive)
	if err != nil || dir == "." {
		return all, err
	}

	dirs, err := t.moduleDirs(ctx)
	if err != nil {
		return nil, err
	}

	var out []entry

	for _, e := range all {
		module, _, _ := strings.Cut(e.name, "/")
		src, ok := dirs[module]

		rel, err := filepath.Rel(dir, src)
		if ok && err == nil && filepath.IsLocal(rel) {
			out = append(out, e)
		}
	}

	return out, nil
}

// entries returns the workspace's functions with directive, sorted by name,
// with each one's summary: the first line of its doc comment.
func entries(ctx context.Context, artifacts *dagger.Artifacts, directive string) ([]entry, error) {
	items, err := artifacts.FilterDirectives([]string{directive}).Items(ctx)
	if err != nil {
		return nil, fmt.Errorf("list %s functions: %w", directive, err)
	}

	out := make([]entry, 0, len(items))
	for _, item := range items {
		segments, err := item.Path(ctx)
		if err != nil {
			return nil, err
		}

		description, err := item.Description(ctx)
		if err != nil {
			return nil, err
		}

		summary, _, _ := strings.Cut(strings.TrimSpace(description), "\n")
		out = append(out, entry{name: strings.Join(segments, "/"), summary: summary})
	}

	slices.SortFunc(out, func(a, b entry) int { return strings.Compare(a.name, b.name) })
	// Each item of a collection lists its check: the check is one entry.
	return slices.CompactFunc(out, func(a, b entry) bool { return a.name == b.name }), nil
}

// checksTable returns the checks of the modules in dir as a Markdown table,
// each linked from a README in dir to where it is declared. The generators'
// own stale checks share one row.
func (t *tables) checksTable(ctx context.Context, dir string) (string, error) {
	checks, err := t.in(ctx, dir, checkDirective)
	if err != nil {
		return "", err
	}

	var b strings.Builder
	b.WriteString("| Check | Fails when |\n| :--- | :--- |\n")

	stale := false

	for _, c := range checks {
		if strings.HasSuffix(c.name, staleSuffix) {
			stale = true

			continue
		}

		name, err := t.linked(ctx, dir, "`"+c.name+"`", c.name)
		if err != nil {
			return "", err
		}

		fails, err := failsWhen(c)
		if err != nil {
			return "", err
		}

		fmt.Fprintf(&b, "| %s | %s |\n", name, cell(fails))
	}

	if stale {
		b.WriteString("| `<generator>/stale` | a generator would change a committed file |\n")
	}

	return b.String(), nil
}

// failsWhen returns what a check's summary says makes it fail: "Patches fails
// when a Talos config patch is not a single typed document." gives "a Talos
// config patch is not a single typed document".
// daggerdoc holds every check's summary to that form.
func failsWhen(c entry) (string, error) {
	s := strings.TrimSuffix(c.summary, ".")
	if _, rest, ok := strings.Cut(s, " fails when "); ok {
		return rest, nil
	}

	return "", fmt.Errorf("the summary of check %s does not say what makes it fail: %q",
		c.name, c.summary)
}

// generatorsTable returns the generators of the modules in dir as a Markdown
// table, each linked from a README in dir to where it is declared. The
// tool modules' bindings generators, which all do the same, share one row.
func (t *tables) generatorsTable(ctx context.Context, dir string) (string, error) {
	generators, err := t.in(ctx, dir, generateDirective)
	if err != nil {
		return "", err
	}

	var b strings.Builder
	b.WriteString("| Generator | What it does |\n| :--- | :--- |\n")

	var bindings []string

	for _, g := range generators {
		if module, ok := strings.CutSuffix(g.name, "/bindings"); ok {
			name, err := t.linked(ctx, dir, "`"+module+"`", g.name)
			if err != nil {
				return "", err
			}

			bindings = append(bindings, name)

			continue
		}

		name, err := t.linked(ctx, dir, "`"+g.name+"`", g.name)
		if err != nil {
			return "", err
		}

		does, err := t.does(ctx, g)
		if err != nil {
			return "", err
		}

		fmt.Fprintf(&b, "| %s | %s |\n", name, cell(does))
	}

	switch {
	case len(bindings) == 1:
		fmt.Fprintf(&b, "| `<tool>/bindings` | regenerates a tool module's `commands.gen.go` "+
			"from its pinned version, for %s |\n", bindings[0])
	case len(bindings) > 1:
		fmt.Fprintf(&b, "| `<tool>/bindings` | regenerates a tool module's `commands.gen.go` "+
			"from its pinned version, for each module marked %s under [Projects](#projects) |\n",
			bindingsMark)
	}

	return b.String(), nil
}

// bindingsMark follows a module in the projects table when it has a bindings
// generator, which the generators table's one bindings row then names.
const bindingsMark = "(bindings)"

// withBindings returns the modules that have a bindings generator, by name.
func (t *tables) withBindings(ctx context.Context) (map[string]bool, error) {
	generators, err := t.of(ctx, generateDirective)
	if err != nil {
		return nil, err
	}

	out := map[string]bool{}

	for _, g := range generators {
		if module, ok := strings.CutSuffix(g.name, "/bindings"); ok {
			out[module] = true
		}
	}

	return out, nil
}

// replaceBetween returns contents with the text between the markers of name
// replaced by table.
func replaceBetween(contents, name, table string) (string, error) {
	begin := "<!-- BEGIN " + name + " -->"
	end := "<!-- END " + name + " -->"

	before, rest, ok := strings.Cut(contents, begin)
	if !ok {
		return "", errors.New("no " + begin + " marker")
	}

	_, after, ok := strings.Cut(rest, end)
	if !ok {
		return "", errors.New("no " + end + " marker")
	}

	return before + begin + "\n\n" + table + "\n" + end + after, nil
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

	byProject := map[string][]string{}

	for name, dir := range dirs {
		if project, ok := projectOf(dir); ok {
			byProject[projectDir(project)] = append(byProject[projectDir(project)], name)
		}
	}

	for _, names := range byProject {
		slices.Sort(names)
	}

	return byProject, nil
}

// projectsTable returns a Markdown table of the projects under modules/, each
// linked to its README from dir, the directory of the README that holds it,
// with what it holds: its modules, each marked when it has bindings, its KRM
// function, which the kustomize module finds, as it does to build and run them,
// and the Go packages of its library and its plain commands, each linked.
func (t *tables) projectsTable(ctx context.Context, dir string) (string, error) {
	dirs, err := t.source.Glob(ctx, projectDir("*/*/"))
	if err != nil {
		return "", err
	}

	goFiles, err := t.source.Glob(ctx, projectDir("*/*/"+libraryGlob))
	if err != nil {
		return "", err
	}

	mains, err := t.source.Glob(ctx, projectDir("*/*/"+commandGlob))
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

	bindings, err := t.withBindings(ctx)
	if err != nil {
		return "", err
	}

	var b strings.Builder
	b.WriteString("| Project | Holds |\n| :--- | :--- |\n")
	slices.Sort(dirs)

	for _, d := range dirs {
		project := strings.TrimSuffix(d, "/")

		names, err := t.moduleCells(ctx, dir, byProject[project], bindings)
		if err != nil {
			return "", err
		}

		name, _ := projectOf(project)

		function, hasFunction, err := t.functionIn(ctx, project)
		if err != nil {
			return "", err
		}

		if hasFunction {
			names = append(names, "KRM function `"+function.name+"`")
		}

		for _, part := range plainParts(project, goFiles, mains, moduleDirs, function.main) {
			l, linkErr := linkTo(dir, "`"+strings.TrimPrefix(part, project+"/")+"`", part, 0)
			if linkErr != nil {
				return "", linkErr
			}

			names = append(names, l)
		}

		link, relErr := filepath.Rel(dir, project)
		if relErr != nil {
			return "", relErr
		}

		fmt.Fprintf(&b, "| [`%s`](%s) | %s |\n", name, filepath.ToSlash(link), strings.Join(names, ", "))
	}

	return b.String(), nil
}

// moduleCells returns modules, each linked from a README in dir to its
// directory and marked when bindings holds it.
func (t *tables) moduleCells(
	ctx context.Context, dir string, modules []string, bindings map[string]bool,
) ([]string, error) {
	cells := make([]string, 0, len(modules))
	for _, m := range modules {
		cell, err := t.moduleLink(ctx, dir, "`"+m+"`", m)
		if err != nil {
			return nil, err
		}

		if bindings[m] {
			cell += " " + bindingsMark
		}

		cells = append(cells, cell)
	}

	return cells, nil
}

// commandGlob is the pattern of the main files of a project's commands, from
// its directory.
const commandGlob = "cmd/*/main.go"

// plainParts returns the directories of what the project in project holds
// besides its modules and its KRM function: the Go packages of its library,
// found among goFiles, then its plain commands, the directories of mains that
// neither hold a module of moduleDirs, as kustomize's cmd/transform holds one
// in .dagger, nor lie in one, nor are function, its KRM function's main
// package's directory, empty when it has none.
func plainParts(
	project string, goFiles, mains []string, moduleDirs map[string]string, function string,
) []string {
	inProject := func(f string) bool { return strings.HasPrefix(f, project+"/") }

	var files []string

	for _, f := range goFiles {
		if inProject(f) {
			files = append(files, f)
		}
	}

	parts := libraryDirs(project, files)
	modules := slices.Collect(maps.Values(moduleDirs))

	var commands []string

	for _, f := range mains {
		d := path.Dir(f)

		module := slices.ContainsFunc(modules, func(m string) bool {
			return m == d || strings.HasPrefix(m, d+"/") || strings.HasPrefix(d, m+"/")
		})
		if !inProject(f) || module || d == function {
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
) (modules []string, function pinTransformer, hasFunction bool, err error) {
	byProject, err := t.projectModules(ctx)
	if err != nil {
		return nil, pinTransformer{}, false, err
	}

	function, hasFunction, err = t.functionIn(ctx, dir)
	if err != nil {
		return nil, pinTransformer{}, false, err
	}

	return byProject[dir], function, hasFunction, nil
}

// runningTables returns two Markdown tables for the project in dir: the
// commands that run its modules and its KRM function, with the summaries Dagger
// shows for them, and the pins it installs from, with where each one comes from.
func (t *tables) runningTables(ctx context.Context, dir string) (string, error) {
	modules, function, hasFunction, err := t.runnable(ctx, dir)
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
		call := "dagger call kustomize function --name=" + function.module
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

	command, err := linkTo(dir, "`dagger call "+m+" service up`", path.Join(source, "main.go"), line)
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
		{checkDirective, "dagger check %s"},
		{generateDirective, "dagger generate --generator=%s -y"},
	} {
		found, ofErr := t.of(ctx, kind.directive)
		if ofErr != nil {
			return ofErr
		}

		for _, e := range found {
			module, _, _ := strings.Cut(e.name, "/")
			if !slices.Contains(modules, module) || strings.HasSuffix(e.name, staleSuffix) {
				continue
			}

			command, linkErr := t.linked(ctx, dir, "`"+fmt.Sprintf(kind.command, e.name)+"`", e.name)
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

// does returns what the generator g does: its summary without its name, for
// one of the workspace's own modules, which daggerdoc holds to that form, and
// its summary as Dagger gives it for any other, such as the SDK's.
func (t *tables) does(ctx context.Context, g entry) (string, error) {
	dirs, err := t.moduleDirs(ctx)
	if err != nil {
		return "", err
	}

	module, _, _ := strings.Cut(g.name, "/")
	if _, own := dirs[module]; !own {
		return strings.TrimSuffix(g.summary, "."), nil
	}

	return predicate(g)
}

// predicate returns e's summary without the function's name it starts with,
// as Go doc comments do: "Images fails when a ..." gives "fails when a ...".
// daggerdoc holds every summary to that form.
func predicate(e entry) (string, error) {
	s := strings.TrimSuffix(e.summary, ".")
	first, rest, ok := strings.Cut(s, " ")

	name := e.name[strings.LastIndex(e.name, "/")+1:]
	if ok && strings.EqualFold(first, strings.ReplaceAll(name, "-", "")) {
		return rest, nil
	}

	return "", fmt.Errorf("the summary of %s does not start with its name: %q", e.name, e.summary)
}

// envFile is the file each module reads its pins from.
const envFile = "env.yaml"

// pinsTable returns a Markdown table of the pins the modules in dir install
// from, one row per pin, as pinRow reads it, or "" when they have none.
func (t *tables) pinsTable(ctx context.Context, dir string) (string, error) {
	pins, err := t.workspacePins(ctx)
	if err != nil {
		return "", err
	}

	sources, err := t.pinSources(ctx)
	if err != nil {
		return "", err
	}

	seen := map[string]bool{}

	var rows []string

	for i := range pins {
		rel, err := filepath.Rel(dir, pins[i].File)
		if path.Base(pins[i].File) != envFile || err != nil || !filepath.IsLocal(rel) {
			continue
		}

		setter, from, value, ok := sources.row(&pins[i])
		if !ok || seen[setter] {
			continue
		}

		seen[setter] = true

		verified, verErr := sources.verified(dir, setter)
		if verErr != nil {
			return "", verErr
		}

		rows = append(rows, fmt.Sprintf("| %#q | %s | %s | %#q |\n", setter, from, verified, value))
	}

	if len(rows) == 0 {
		return "", nil
	}

	slices.Sort(rows)

	return "| Pin | Pinned by | Verified by | Value |\n| :--- | :--- | :--- | :--- |\n" +
		strings.Join(rows, ""), nil
}

// source says what pins setter: the pin transformer of owners that pins it, or
// the generator that derives it from a file of the workspace.
func source(setter string, owners map[string]string) string {
	file, part, ok := derived(setter)
	if !ok {
		return "`" + owners[setter] + "`"
	}

	file = "`" + file + "`"

	switch part {
	case "":
		return "derived from " + file
	case "digest":
		return "an image digest, derived from " + file
	default:
		// A platform, such as linux/amd64: the setter pins the SHA-256 of
		// the release's CLI archive for it.
		return "a CLI archive's SHA-256, derived from " + file
	}
}

// derived returns the workspace file a setter names, such as dagger.toml, and
// the part of what is derived from it the setter takes after an @, such as
// digest: a setter of a value a generator derives from that file, never one
// a pin transformer reads from a registry. A file is a name with an extension
// and no directory, as a Transformer's name or an image never is.
func derived(setter string) (file, part string, ok bool) {
	file, ok = khrespins.SetterFile(setter)
	if !ok {
		return "", "", false
	}

	_, part, _ = strings.Cut(setter, "@")

	return file, part, true
}
