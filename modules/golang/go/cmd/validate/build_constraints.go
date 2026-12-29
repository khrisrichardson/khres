// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"go/build"
	"go/build/constraint"
	"io"
	"path"
	"slices"
	"strings"

	"dagger.io/dagger/core"
	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"
	"golang.org/x/mod/modfile"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"

	"dagger/go-validate/internal/dagger"
	gotool "dagger/go-validate/internal/dagger/clients/golang"
)

// buildConstraintsFiles is what BuildConstraints reads: what loading the workspace's Go
// packages does, since go vet loads those a declared build includes. Each go.mod says
// too what module a file is in and what directories it ignores.
var buildConstraintsFiles = declaration.Files{Inputs: module.PackageFiles}

const (
	// constraintLines matches each line that may be a build constraint, and more:
	// go/build says which are.
	constraintLines = `^\s*//\s*(go:build|\+build)\b`
	// byDesign is the tag of a file that no build is meant to include, such as a
	// program run by its name. The go command's documentation names it for that.
	byDesign = "ignore"
	// buildsProperty is the property of BuildConstraints' run that names the builds
	// declared for it.
	buildsProperty = "builds"
	// ruleUnbuilt and ruleVainBuild are the rules of BuildConstraints' own findings, and
	// ruleVet is that of go vet's.
	ruleUnbuilt   = "no-build-includes-file"
	ruleVainBuild = "build-includes-no-file"
	ruleVet       = "go-vet"
)

// BuildConstraints fails when no build the checks run includes a Go file.
//
// A build constraint, a //go:build line or a name such as x_windows.go, can leave a
// file out of a build, and the go command says nothing of it. The checks build for one
// platform with no tags of their own: go test with cgo and the race detector, and the
// rest, golangci-lint among them, with neither. A file in neither build may not
// compile, or may hold what a linter would find, and every other check passes.
//
// A repository declares the other builds it has with the setting builds, and a file
// that one of them includes is no finding for it. This check runs go vet for that
// build, without cgo, on each package with such a file, which compiles the package and
// its tests, and finds what go vet does. It runs no test there. A declared build that
// includes no file the others leave out is a finding.
//
// The go command's own rules decide, with the pinned toolchain's platform, tags and
// releases, so a package whose every file is left out is found too, which go list
// does not list. A file it ignores by design is no finding: one in testdata or
// vendor, one whose name, or a directory's in its module, starts with _ or a dot, one
// in a directory its go.mod ignores, and one that the tag ignore includes.
//
// Its receipt examines each other Go file of a module, the generated ones too, and
// finds each that no build includes, at its constraint.
// +check
func (v *GoValidate) BuildConstraints(ctx context.Context, ws *dagger.Workspace) error {
	run := v.buildConstraintsRun(ctx, ws, buildConstraintsFiles)
	outcome.Record(ctx, run)

	return outcome.Err(run)
}

// BuildConstraintsReport returns the SARIF 2.1.0 log of the run BuildConstraints
// judges, however it ended: clean, with findings, or could not run, which only its
// invocation's executionSuccessful tells apart. A check that passes returns nothing,
// so this is where a caller reads what a clean one examined: each Go file, for the
// builds the run's builds property declares.
func (v *GoValidate) BuildConstraintsReport(
	ctx context.Context,
	ws *dagger.Workspace,
	// A value made for this one run. The check runs again for a new one, and the
	// report repeats it, as the nonce of its run's properties, so a report
	// that does is not an earlier run's.
	// +optional
	nonce string,
) (*core.File, error) {
	run := v.buildConstraintsRun(ctx, ws, buildConstraintsFiles)
	outcome.Repeat(run, nonce)

	log, err := outcome.Log(run)
	if err != nil {
		return nil, err
	}

	return core.NewFile("build-constraints.sarif", log), nil
}

// buildConstraintsRun returns the receipt of BuildConstraints with the declared builds,
// which reads what files declares, however it ended.
func (v *GoValidate) buildConstraintsRun(
	ctx context.Context, ws *dagger.Workspace, files declaration.Files,
) *sarif.Run {
	src := files.Source(ws)

	return receipt(ctx, "go-validate build-constraints", func(run *sarif.Run) error {
		outcome.Property(run, buildsProperty, slices.Concat([]string{}, v.Builds))

		declared, err := declaredBuilds(v.Builds)
		if err != nil {
			return err
		}

		return v.judgeConstraints(ctx, src, declared, run)
	})
}

// judgeConstraints fills run with each Go file of src that the go command does not
// ignore, each that neither a build the checks run nor one of declared includes, and
// what go vet finds in the rest, and returns why it could not run, if it could not.
func (v *GoValidate) judgeConstraints(
	ctx context.Context, src *core.Directory, declared []declaredBuild, run *sarif.Run,
) error {
	mods, err := module.GoModContents(ctx, src)
	if err != nil {
		return err
	}

	modules, err := ignoredDirs(mods)
	if err != nil {
		return err
	}

	files, contents, err := constrained(ctx, treedirectory.Tree{Directory: src}, modules)
	if err != nil {
		return err
	}

	ctr := gotool.New().Ctr()

	checked, err := checkedContexts(ctx, ctr)
	if err != nil {
		return err
	}

	others, err := declaredContexts(ctx, ctr, declared)
	if err != nil {
		return err
	}

	unbuilt, only, err := leftOut(files, contents, checked, others)
	if err != nil {
		return err
	}

	var (
		vain []finding
		runs []vetting
	)

	for i, b := range declared {
		if !only[i].included {
			vain = append(vain, finding{file: declaration.Config, message: "builds declares " +
				b.name + ", which includes no file the checks leave out: drop it from the list"})
		}

		vets, vetErr := vettings(b, only[i].files, modules)
		if vetErr != nil {
			return vetErr
		}

		runs = append(runs, vets...)
	}

	vetted, err := v.vetAll(ctx, src, runs)
	if err != nil {
		return err
	}

	outcome.Reported(run, outcome.KindFile, files...)
	judge(run, ruleUnbuilt, unbuilt)
	judgeToo(run, ruleVainBuild, vain)
	judgeToo(run, ruleVet, vetted)

	return nil
}

// judgeToo adds found to what run found, a result of rule each, as judge does.
func judgeToo(run *sarif.Run, rule string, found []finding) {
	before := run.Results
	judge(run, rule, found)
	run.Results = append(before, run.Results...)
}

// constrained returns the Go files of source that the go command does not ignore in
// modules, and the contents of each with a line that may be a build constraint.
func constrained(
	ctx context.Context, source tree.Tree, modules moduleIgnores,
) (files []string, contents map[string]string, err error) {
	if files, err = source.Glob(ctx, module.GoSources); err != nil {
		return nil, nil, err
	}

	files = slices.DeleteFunc(files, modules.ignored)

	matches, err := source.Search(ctx, constraintLines, []string{module.GoSources})
	if err != nil {
		return nil, nil, err
	}

	contents = map[string]string{}

	for _, m := range matches {
		if _, read := contents[m.File]; read || !slices.Contains(files, m.File) {
			continue
		}

		if contents[m.File], err = source.Contents(ctx, m.File); err != nil {
			return nil, nil, err
		}
	}

	return files, contents, nil
}

// moduleIgnores are the directories each Go module's go.mod ignores, by the module's
// directory.
type moduleIgnores map[string][]string

// ignoredDirs returns the directories each of mods ignores, the go.mod of every module
// by its directory.
func ignoredDirs(mods map[string]string) (moduleIgnores, error) {
	ignores := make(moduleIgnores, len(mods))

	for dir, contents := range mods {
		file := path.Join(dir, goMod)

		f, err := modfile.ParseLax(file, []byte(contents), nil)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", file, err)
		}

		ignores[dir] = []string{}
		for _, i := range f.Ignore {
			ignores[dir] = append(ignores[dir], i.Path)
		}
	}

	return ignores, nil
}

// moduleOf returns the directory of the module that file is in, and the elements of the
// path from there to its directory, or false when it is in none.
func (m moduleIgnores) moduleOf(file string) (dir string, below []string, ok bool) {
	for dir = path.Dir(file); ; dir = path.Dir(dir) {
		if _, ok = m[dir]; ok {
			return dir, below, true
		}

		if dir == "." {
			return "", nil, false
		}

		below = slices.Insert(below, 0, path.Base(dir))
	}
}

// ignored reports whether the go command leaves file out of every pattern of its
// module, such as ./..., whatever its constraint, or file is in no module.
func (m moduleIgnores) ignored(file string) bool {
	if strings.HasPrefix(path.Base(file), "_") || strings.HasPrefix(path.Base(file), ".") {
		return true
	}

	// A module in one of these is a test's own, or a copy, as its other files are.
	if strings.Contains("/"+file, "/testdata/") || strings.Contains("/"+file, "/vendor/") {
		return true
	}

	dir, below, ok := m.moduleOf(file)

	return !ok || ignoredBelow(below, m[dir])
}

// ignoredBelow reports whether the go command ignores the directory at dirs, its path's
// elements from its module, whose go.mod ignores patterns: one that starts with ./ from
// the module's directory, and any other wherever it is.
func ignoredBelow(dirs, patterns []string) bool {
	if slices.ContainsFunc(dirs, func(d string) bool {
		return strings.HasPrefix(d, "_") || strings.HasPrefix(d, ".")
	}) {
		return true
	}

	at := "/" + strings.Join(dirs, "/") + "/"

	return slices.ContainsFunc(patterns, func(p string) bool {
		dir, fromModule := strings.CutPrefix(p, "./")
		dir = "/" + strings.Trim(dir, "/") + "/"

		return fromModule && strings.HasPrefix(at, dir) || !fromModule && strings.Contains(at, dir)
	})
}

// onlyIn is what a declared build has that no build the checks run does.
type onlyIn struct {
	// files are those it includes.
	files []string
	// included is whether it includes any, or would with the tag byDesign.
	included bool
}

// leftOut returns each of files that no build of checked includes, nor would with the
// tag byDesign: as a finding, at its constraint, when none of declared does either, and
// under each of declared that does. contents holds each file with a line that may be a
// constraint.
func leftOut(
	files []string, contents map[string]string, checked, declared []build.Context,
) (unbuilt []finding, only []onlyIn, err error) {
	only = make([]onlyIn, len(declared))

	for _, file := range files {
		in, err := includes(checked, file, contents[file], byDesign)
		if err != nil {
			return nil, nil, err
		}

		if in {
			continue
		}

		for i := range declared {
			as := declared[i : i+1]

			// It read the constraint above, so it can't fail to here.
			built, _ := includes(as, file, contents[file])
			if built {
				only[i].files = append(only[i].files, file)
			}

			meant, _ := includes(as, file, contents[file], byDesign)
			only[i].included = only[i].included || meant
			in = in || meant
		}

		if !in {
			unbuilt = append(unbuilt, unbuiltFile(checked, file, contents[file]))
		}
	}

	return unbuilt, only, nil
}

// unbuiltFile returns the finding of file, with contents, which no build includes. It is
// left out of those of checked by its constraint, or by its name alone.
func unbuiltFile(checked []build.Context, file, contents string) finding {
	line, why := constraintOf(contents)

	if named, err := includes(checked, file, ""); err == nil && !named {
		line, why = 0, "its name is for another platform"
	}

	return finding{
		file: file, line: line, message: "no build the checks run includes this file: " + why +
			"; declare a build that does in go-validate's setting builds, or remove the constraint",
	}
}

// includes reports whether one of builds, given tags too, includes the Go file at file
// with contents, as go/build decides.
func includes(builds []build.Context, file, contents string, tags ...string) (bool, error) {
	if contents == "" {
		contents = "package p\n"
	}

	for i := range builds {
		b := builds[i]
		b.BuildTags = slices.Concat(b.BuildTags, tags)
		b.OpenFile = func(string) (io.ReadCloser, error) {
			return io.NopCloser(strings.NewReader(contents)), nil
		}

		ok, err := b.MatchFile(path.Dir(file), path.Base(file))
		if err != nil {
			return false, fmt.Errorf("read the build constraint of %s: %w", file, err)
		}

		if ok {
			return true, nil
		}
	}

	return false, nil
}

// constraintOf returns the build constraint of a Go file's contents, with its line: its
// //go:build line, or with none, the first of its // +build lines.
func constraintOf(contents string) (line int, text string) {
	for n, l := range strings.Split(contents, "\n") {
		l = strings.TrimSpace(l)

		switch {
		case strings.HasPrefix(l, "package "):
			return line, text
		case constraint.IsGoBuild(l):
			return n + 1, l
		case constraint.IsPlusBuild(l) && line == 0:
			line, text = n+1, l
		}
	}

	return line, text
}
