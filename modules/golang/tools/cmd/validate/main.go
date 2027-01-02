// Package main is a Dagger module that checks the workspace's Go modules with
// deadcode for functions nothing in the workspace reaches.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/version"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync"

	gomodule "github.com/khrisrichardson/khres/modules/golang/go/pkg/module"
	daggertoml "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/dagger/toml"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery/directory"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"
	"golang.org/x/mod/modfile"

	"dagger.io/dagger/core"

	"dagger/tools-validate/internal/dagger"
	"dagger/tools-validate/internal/dagger/clients/deadcode"
	gotool "dagger/tools-validate/internal/dagger/clients/golang"
)

// ToolsValidate checks the workspace's Go modules with deadcode.
type ToolsValidate struct {
	// Private names the modules asked of no public host, as GOPRIVATE does.
	Private string
	// PrivateModules are the private modules the caller gives, if any.
	PrivateModules *dagger.Directory
	// ModuleProxy says where the other modules are read, as GOPROXY does.
	ModuleProxy string
	// ChecksumDatabase is the one they are checked by, as GOSUMDB names it.
	ChecksumDatabase string
}

// New returns the checks.
func New(
	// The Go modules to ask no public host about, a value of GOPRIVATE, such as
	// example.com/team: the one the update policy states, when it does.
	// +optional
	private string,
	// Those modules, laid out as a Go module proxy serves them, so that the check
	// needs no access to their hosts. One that is not there is fetched from its own.
	// +optional
	privateModules *dagger.Directory,
	// Where to read the other modules, a value of GOPROXY, such as
	// https://go.example.com/mirror: the one the update policy states, when it does.
	// +optional
	moduleProxy string,
	// The checksum database to check them by, a value of GOSUMDB: the one the update
	// policy states, when it does.
	// +optional
	checksumDatabase string,
) *ToolsValidate {
	return &ToolsValidate{
		Private: private, PrivateModules: privateModules,
		ModuleProxy: moduleProxy, ChecksumDatabase: checksumDatabase,
	}
}

// unreachableFiles is what Unreachable reads: the Go packages.
var unreachableFiles = declaration.Files{
	Inputs: slices.Concat(gomodule.PackageFiles, []string{declaration.Config}),
}

// Unreachable fails when deadcode finds a function that nothing reaches.
//
// It fails too when deadcode could not run.
//
// A function is unreachable only when no root reaches it. Libraries that
// require one another are analyzed together, through one go.work that uses
// them all, so a function another library calls counts as reached; libraries
// that share no requirement are analyzed apart, since their build lists need
// not agree. Dagger modules, built on their own, are analyzed one by one. A
// library a Dagger module requires, such as modules/khrisrichardson/khres/engine, is
// reached from those modules too, so its function is reported only when the
// libraries' run and every run of a module that loads its package all find it
// unreachable. A library with no program and no test has nothing to start from: it is not
// analyzed, and the receipt notes it. Its receipt examines each Go module and finds each function
// reported, at its file, line and column.
// +check
func (v *ToolsValidate) Unreachable(ctx context.Context, ws *dagger.Workspace) error {
	pinned, err := deadcode.New().Pinned(ctx)
	run := outcome.NewRun("deadcode", pinned)

	var src *core.Directory
	if err == nil {
		src, err = directory.Resolved(ctx, ws, unreachableFiles)
	}

	if err == nil {
		err = v.analyze(ctx, src, run)
	}

	if err != nil {
		// A guard's error path is never a pass: what failed is why it could
		// not run, and the receipt says so.
		outcome.Failed(run, declaration.Explain(err))
	}

	outcome.Record(ctx, run)

	return outcome.Err(run)
}

// analyze runs deadcode over the Go modules of src and fills run with the modules it
// analyzed and each function it reports, and returns why it could not run, if it could
// not.
func (v *ToolsValidate) analyze(
	ctx context.Context, src *core.Directory, run *sarif.Run,
) error {
	mods, err := gomodule.GoModules(ctx, src)
	if err != nil {
		return err
	}

	daggerModules, err := daggertoml.ModuleDirs(ctx, treedirectory.Tree{Directory: src})
	if err != nil {
		return err
	}

	libraries, standalone := partition(mods, daggerModules)
	seen := &verdict{
		shared:     sharedLibraries(libraries, standalone),
		candidates: map[string]finding{},
	}

	checks := standalone
	groups := libraryGroups(libraries)
	members := map[string][]gomodule.GoModule{}

	for i, g := range groups {
		work := fmt.Sprintf(workFile, i)
		members[work] = g

		contents, workErr := goWork(g)
		if workErr != nil {
			return workErr
		}

		src = src.WithNewFile(work, contents)
		// A group runs from the root, as a module whose path is its go.work.
		checks = append(checks, gomodule.GoModule{Path: ".", Module: work})
	}

	err = gomodule.Each(ctx, checks, func(ctx context.Context, t gomodule.GoModule) error {
		if t.Path == "." {
			return v.analyzeLibraries(ctx, src, t, members[t.Module], seen)
		}

		return v.analyzeModule(ctx, src, t, seen)
	})
	if err != nil {
		return err
	}

	examined := make([]string, 0, len(mods))

	for _, m := range mods {
		if !slices.Contains(seen.rootless, m.Path) {
			examined = append(examined, m.Path)
		}
	}

	if len(examined) == 0 && len(seen.rootless) > 0 {
		return errNoRoot
	}

	judge(run, examined, seen.findings())
	noteRootless(run, seen.rootless)

	return nil
}

// analyzeLibraries records in seen what deadcode finds in the libraries of group together, by
// the go.work that t names.
func (v *ToolsValidate) analyzeLibraries(
	ctx context.Context, src *core.Directory, t gomodule.GoModule, group []gomodule.GoModule,
	seen *verdict,
) error {
	patterns := make([]string, 0, len(group))
	filter := make([]string, 0, len(group))

	for _, l := range group {
		patterns = append(patterns, "./"+l.Path+"/...")
		filter = append(filter, l.Module)
	}

	found, err := v.deadcodeRun(ctx, src, t, deadcodeArgs(moduleFilter(filter), patterns...))
	if hasNoRoot(err) {
		seen.addRootless(group)

		return nil
	}

	if err != nil {
		return err
	}

	seen.addLibraries(found)

	return nil
}

// analyzeModule records in seen what deadcode finds in the Dagger module t: its own functions,
// and those of the shared libraries it requires.
func (v *ToolsValidate) analyzeModule(
	ctx context.Context, src *core.Directory, t gomodule.GoModule, seen *verdict,
) error {
	filter := []string{t.Module}

	for _, r := range t.Requires {
		if seen.shared[r] {
			filter = append(filter, r)
		}
	}

	found, err := v.deadcodeRun(ctx, src, t, deadcodeArgs(moduleFilter(filter), "./..."))
	if err != nil {
		return err
	}

	loaded, err := v.loadedPackages(ctx, src, t)
	if err != nil {
		return err
	}

	seen.addModule(found, loaded)

	return nil
}

// errNoRoot is why no module could be analyzed.
var errNoRoot = errors.New("no Go module has a program or a test, which is what deadcode starts " +
	"from: leave it out of what this workspace runs, or give one a test")

// hasNoRoot reports whether err is deadcode's refusal of packages with no program and no
// test, from which it could tell what is reached.
func hasNoRoot(err error) bool {
	exec, ok := errors.AsType[*core.ExecError](err)

	return ok && strings.Contains(exec.Stderr, "no main packages")
}

// noteRootless adds a note to run of the modules at dirs, which were not analyzed.
func noteRootless(run *sarif.Run, dirs []string) {
	if len(dirs) == 0 {
		return
	}

	slices.Sort(dirs)
	run.Invocations[0].AddToolExecutionNotification(sarif.NewNotification().WithLevel("note").
		WithDescriptor(sarif.NewReportingDescriptorReference().WithID("no-root")).
		WithMessage(sarif.NewTextMessage("not analyzed, since they have no program and no test to " +
			"start from: " + strings.Join(dirs, ", "))))
}

// judge fills run with examined, the Go modules deadcode analyzed, and found,
// each function it reports, at its file, line and column.
func judge(run *sarif.Run, examined []string, found []finding) {
	run.Results = []*sarif.Result{}

	outcome.Given(run, outcome.KindDirectory, examined...)

	for _, f := range found {
		run.Results = append(run.Results, sarif.NewRuleResult("unreachable-func").
			WithMessage(sarif.NewTextMessage("unreachable func: "+f.name)).
			WithLocations([]*sarif.Location{sarif.NewLocationWithPhysicalLocation(
				sarif.NewPhysicalLocation().
					WithArtifactLocation(sarif.NewSimpleArtifactLocation(f.file)).
					WithRegion(sarif.NewRegion().WithStartLine(f.line).WithStartColumn(f.column)))}))
	}

	run.Invocations[0].WithExecutionSuccessful(true)
}

// moduleFilter returns the -filter that matches the packages of the modules
// paths, and no others.
func moduleFilter(paths []string) string {
	quoted := make([]string, 0, len(paths))
	for _, p := range paths {
		quoted = append(quoted, regexp.QuoteMeta(p))
	}

	return "^(" + strings.Join(quoted, "|") + ")(/|$)"
}

// deadcodeArgs returns deadcode's arguments: tests are roots, output is JSON,
// and only functions in packages matching filter are reported.
func deadcodeArgs(filter string, patterns ...string) []string {
	return append([]string{"-test", "-json", "-filter", filter}, patterns...)
}

// partition splits the modules into libraries, analyzed together, and Dagger
// modules, those whose directory is among daggerModules, each analyzed on its
// own.
func partition(
	mods []gomodule.GoModule, daggerModules []string,
) (libraries, standalone []gomodule.GoModule) {
	for _, t := range mods {
		if !slices.Contains(daggerModules, t.Path) {
			libraries = append(libraries, t)
		} else {
			standalone = append(standalone, t)
		}
	}

	return libraries, standalone
}

// deadcodeIn returns deadcode for module t of src, with args, or its default
// arguments when there are none, run with the go.work goWorkOf picks for t. It takes the
// private modules from where the settings say.
func (v *ToolsValidate) deadcodeIn(
	src *core.Directory, t gomodule.GoModule, args []string,
) *deadcode.Deadcode {
	d := deadcode.New(deadcode.DeadcodeOpts{Args: args})

	return d.WithCtr(gotool.New(gotool.GolangOpts{Source: src}).WithWorkDir(t.Path).
		WithPrivate(gotool.GolangWithPrivateOpts{
			Patterns: v.Private, Modules: v.PrivateModules,
		}).
		WithModuleProxy(gotool.GolangWithModuleProxyOpts{
			Proxy: v.ModuleProxy, ChecksumDatabase: v.ChecksumDatabase,
		}).
		Ctr().
		WithFile(installed, d.Binary()).
		WithEntrypoint([]string{installed}).
		WithEnvVariable("GOWORK", goWorkOf(t)))
}

// goWorkOf returns the GOWORK deadcode runs with in t: for a group of libraries,
// analyzed together from the root as a module whose path is its go.work, that
// go.work, and off for a Dagger module, which a go.work at the root must not
// reach, since Dagger builds it on its own.
func goWorkOf(t gomodule.GoModule) string {
	if path.Ext(t.Module) != ".work" {
		return "off"
	}

	return path.Join(mount, t.Module)
}

// libraryGroups splits the libraries into groups, each the libraries that
// require one another, directly or through others of the group. A library
// that requires no other library, and none requires, is a group of its own.
func libraryGroups(libraries []gomodule.GoModule) [][]gomodule.GoModule {
	dirOf := map[string]string{}
	for _, l := range libraries {
		dirOf[l.Module] = l.Path
	}

	parent := map[string]string{}

	var find func(string) string

	find = func(d string) string {
		if p, ok := parent[d]; ok && p != d {
			parent[d] = find(p)

			return parent[d]
		}

		parent[d] = d

		return d
	}
	for _, l := range libraries {
		find(l.Path)

		for _, r := range l.Requires {
			if d, ok := dirOf[r]; ok {
				parent[find(d)] = find(l.Path)
			}
		}
	}

	byRoot := map[string][]gomodule.GoModule{}

	for _, l := range libraries {
		root := find(l.Path)
		byRoot[root] = append(byRoot[root], l)
	}

	groups := make([][]gomodule.GoModule, 0, len(byRoot))
	for _, root := range slices.Sorted(maps.Keys(byRoot)) {
		groups = append(groups, byRoot[root])
	}

	return groups
}

// sharedLibraries returns the library module paths some Dagger module requires.
func sharedLibraries(libraries, standalone []gomodule.GoModule) map[string]bool {
	library := map[string]bool{}
	for _, l := range libraries {
		library[l.Module] = true
	}

	shared := map[string]bool{}

	for _, t := range standalone {
		for _, r := range t.Requires {
			if library[r] {
				shared[r] = true
			}
		}
	}

	return shared
}

// verdict collects the runs' findings and decides which are reported.
type verdict struct {
	mu sync.Mutex
	// shared are the library modules some Dagger module requires.
	shared map[string]bool
	// reported are the findings to report.
	reported []finding
	// candidates are the functions of shared libraries the libraries' run found
	// unreachable; runs are what each Dagger module's run saw of them.
	candidates map[string]finding
	runs       []moduleRun
	// rootless are the directories of the libraries that have no program and no test.
	rootless []string
}

// addRootless records that no library of group has a program or a test.
func (v *verdict) addRootless(group []gomodule.GoModule) {
	v.mu.Lock()
	defer v.mu.Unlock()

	for _, l := range group {
		v.rootless = append(v.rootless, l.Path)
	}
}

// addLibraries records the libraries' run: a function of a shared library is
// a candidate, any other is reported.
func (v *verdict) addLibraries(found []finding) {
	v.mu.Lock()
	defer v.mu.Unlock()

	for _, f := range found {
		if owner(f.pkg, v.shared) != "" {
			v.candidates[f.key()] = f

			continue
		}

		v.reported = append(v.reported, f)
	}
}

// addModule records a Dagger module's run: its own functions are reported,
// and what it saw of the shared libraries is kept for the verdict.
func (v *verdict) addModule(found []finding, loaded map[string]bool) {
	v.mu.Lock()
	defer v.mu.Unlock()

	r := moduleRun{loaded: loaded, unreachable: map[string]bool{}}

	for _, f := range found {
		if owner(f.pkg, v.shared) == "" {
			v.reported = append(v.reported, f)

			continue
		}

		r.unreachable[f.key()] = true
	}

	v.runs = append(v.runs, r)
}

// findings returns every finding, and each candidate no Dagger module's run
// reaches, by file, line and column.
func (v *verdict) findings() []finding {
	reported := slices.Clone(v.reported)
	for key, f := range v.candidates {
		if !slices.ContainsFunc(v.runs, func(r moduleRun) bool { return r.reaches(key, f.pkg) }) {
			reported = append(reported, f)
		}
	}

	slices.SortFunc(reported, func(a, b finding) int {
		return cmp.Or(strings.Compare(a.file, b.file), cmp.Compare(a.line, b.line),
			cmp.Compare(a.column, b.column))
	})

	return reported
}

// moduleRun is what one Dagger module's deadcode run saw of the shared
// libraries: the packages it loaded, and their functions it found unreachable.
type moduleRun struct {
	loaded      map[string]bool
	unreachable map[string]bool
}

// reaches reports whether the run loaded pkg and reached its function key.
func (r moduleRun) reaches(key, pkg string) bool {
	return r.loaded[pkg] && !r.unreachable[key]
}

// finding is one function deadcode found unreachable, at its file, relative to
// the workspace root, line and column.
type finding struct {
	pkg, name, file string
	line, column    int
}

func (f finding) key() string { return f.pkg + "." + f.name }

// report is deadcode's -json output: the packages with unreachable functions.
type report []struct {
	Path  string `json:"Path"`
	Funcs []struct {
		Name     string `json:"Name"`
		Position struct {
			File string `json:"File"`
			Line int    `json:"Line"`
			Col  int    `json:"Col"`
		} `json:"Position"`
	} `json:"Funcs"`
}

// deadcodeRun runs deadcode with args in module t and returns what it found,
// with positions relative to the workspace root.
func (v *ToolsValidate) deadcodeRun(
	ctx context.Context, src *core.Directory, t gomodule.GoModule, args []string,
) ([]finding, error) {
	out, err := v.deadcodeIn(src, t, args).Run(ctx)
	if err != nil {
		return nil, err
	}

	var r report
	if strings.TrimSpace(out) != "" {
		if err := json.Unmarshal([]byte(out), &r); err != nil {
			return nil, fmt.Errorf("parse deadcode output: %w", err)
		}
	}

	var found []finding

	for _, p := range r {
		for _, fn := range p.Funcs {
			found = append(found, finding{
				pkg: p.Path, name: fn.Name, file: workspaceFile(t, fn.Position.File),
				line: fn.Position.Line, column: fn.Position.Col,
			})
		}
	}

	return found, nil
}

// workspaceFile returns file, a position deadcode reported in module t,
// relative to the workspace root: deadcode gives a file absolute when it lies
// outside the directory it runs in, t's, and relative to that directory when
// inside.
func workspaceFile(t gomodule.GoModule, file string) string {
	if path.IsAbs(file) {
		return strings.TrimPrefix(file, mount+"/")
	}

	return path.Join(t.Path, file)
}

// loadedPackages returns the packages module t's packages and tests load.
func (v *ToolsValidate) loadedPackages(
	ctx context.Context, src *core.Directory, t gomodule.GoModule,
) (map[string]bool, error) {
	ctr := v.deadcodeIn(src, t, nil).Ctr()

	out, err := ctr.WithExec([]string{"go", "list", "-deps", "-test", "./..."}).Stdout(ctx)
	if err != nil {
		return nil, fmt.Errorf("list packages: %w", err)
	}

	loaded := map[string]bool{}
	for line := range strings.FieldsSeq(out) {
		loaded[line] = true
	}

	return loaded, nil
}

// owner returns the shared library module pkg belongs to, or "".
func owner(pkg string, shared map[string]bool) string {
	for mod := range shared {
		if pkg == mod || strings.HasPrefix(pkg, mod+"/") {
			return mod
		}
	}

	return ""
}

const (
	// installed is where deadcode is put in the Go toolchain's container.
	installed = "/usr/local/bin/deadcode"
	// mount is where the golang module mounts the source.
	mount = "/mnt"
	// workFile names the temporary go.work that joins one group of libraries,
	// by the group's number.
	workFile = "deadcode-%d.go.work"
)

// goWork returns a go.work that uses every library module, at the newest Go
// version any of them declares, since a go.work may not be older than its
// modules.
func goWork(libraries []gomodule.GoModule) (string, error) {
	work := &modfile.WorkFile{Syntax: &modfile.FileSyntax{}}

	newest := ""
	for _, t := range libraries {
		if version.Compare("go"+t.GoVersion, "go"+newest) > 0 {
			newest = t.GoVersion
		}

		if err := work.AddUse("./"+t.Path, t.Module); err != nil {
			return "", fmt.Errorf("go.work: use %s: %w", t.Path, err)
		}
	}

	if newest != "" {
		if err := work.AddGoStmt(newest); err != nil {
			return "", fmt.Errorf("go.work: %w", err)
		}
	}

	return string(modfile.Format(work.Syntax)), nil
}
