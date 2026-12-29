// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/collection"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"

	"dagger/go-validate/internal/dagger"
	gotool "dagger/go-validate/internal/dagger/clients/golang"
)

// Fuzz fuzzes each Go fuzz target of the workspace, for as long as each says, and
// returns a Markdown table of them: how long each was fuzzed, how many inputs it was
// given, and how many of those reached code no input before them had.
//
// It is not a check, since what it finds depends on how long it looks and not only on
// the source: modules/test runs each target's seed inputs, the same ones every time.
// It fails when a target fails on an input, and gives the input as the file to add to
// the target's seeds. A target that was given no input is one that could not run.
//
// The targets run one after another, since go test fuzzes one with every processor,
// and without the race detector, which tries several times fewer inputs. Inputs that
// reached new code stay in Go's cache, where the next run starts from them.
func (v *GoValidate) Fuzz(
	ctx context.Context, ws *dagger.Workspace,
	// How long to fuzz each target, as go test's -fuzztime takes it.
	// +default="30s"
	each string,
	// A value made for this one run. The targets are fuzzed again for a new one,
	// where the same one is answered from Dagger's cache.
	// +optional
	nonce string,
) (string, error) {
	paths, root, err := collection.Root(ctx, ws, modulesFiles)
	if err != nil {
		return "", err
	}

	version, err := gotool.New(gotool.GolangOpts{Source: root}).Pinned(ctx)
	run := outcome.NewRun("go test -fuzz", version)

	var fuzzed []trial

	if err == nil {
		fuzzed, err = v.fuzzTargets(ctx, root, paths, each, nonce, run)
	}

	if err != nil {
		outcome.Failed(run, declaration.Explain(err))
	}

	outcome.Record(ctx, run)

	return table(fuzzed), outcome.Err(run)
}

// fuzzTargets fuzzes each target of the Go modules at paths of root, into run, and returns
// what each came to. One that could not run keeps no other from it, and the error says
// too what the others found, which a run that could not run does not list.
func (v *GoValidate) fuzzTargets(
	ctx context.Context, root *dagger.Directory, paths []string, each, nonce string,
	run *sarif.Run,
) ([]trial, error) {
	targets, err := targetsIn(ctx, treedirectory.Tree{Directory: root}, paths)
	if err != nil {
		return nil, err
	}

	var (
		g      *gotool.Golang
		module string
		done   []trial
		failed []error
	)

	run.Results = []*sarif.Result{}

	for _, t := range targets {
		if g == nil || t.module != module {
			source, err := collection.Source(ctx, root, modulesFiles, t.module)
			if err != nil {
				return nil, err
			}

			g, module = v.toolchain(source).WithWorkDir(t.module), t.module
			g = g.WithModules(g.Modules())
			g = g.WithCtr(declaration.WithNonce(g.Ctr(), nonce))
		}

		tried, err := try(ctx, g, t, each)
		if err != nil {
			failed = append(failed, fmt.Errorf("fuzz %s: %w", t, err))

			continue
		}

		done = append(done, tried)

		outcome.Reported(run, outcome.KindGoPackage, path.Join(t.module, t.pkg))

		if tried.found != "" {
			run.Results = append(run.Results, result(
				ruleFailingInput, path.Join(t.module, t.pkg), t.name, []string{tried.found}))
		}
	}

	if len(failed) > 0 {
		for _, r := range run.Results {
			failed = append(failed, errors.New(*r.Message.Text))
		}

		return done, errors.Join(failed...)
	}

	run.Invocations[0].WithExecutionSuccessful(true)

	return done, nil
}

// target is a fuzz target: its name, its package's directory, relative to its module's,
// and its module's, relative to the workspace.
type target struct{ module, pkg, name string }

// String returns t as a reader finds it: its package's directory, a dot and its name.
func (t target) String() string { return path.Join(t.module, t.pkg) + "." + t.name }

// targetsIn returns the fuzz targets of the Go modules of source at the directories
// modules, sorted: those its test files declare, as go test reads them.
func targetsIn(ctx context.Context, source tree.Tree, modules []string) ([]target, error) {
	hits, err := source.Search(ctx, "func "+fuzzPrefix, []string{"**/*_test.go"})
	if err != nil {
		return nil, fmt.Errorf("find the fuzz targets: %w", err)
	}

	files := map[string]bool{}

	var targets []target

	for i := range hits {
		file := hits[i].File

		module, pkg, ok := place(file, modules)
		if !ok || files[file] {
			continue
		}

		files[file] = true

		contents, err := source.Contents(ctx, file)
		if err != nil {
			return nil, err
		}

		names, err := testsIn(file, contents)
		if err != nil {
			return nil, err
		}

		for _, name := range names {
			if strings.HasPrefix(name, fuzzPrefix) {
				targets = append(targets, target{module, pkg, name})
			}
		}
	}

	if len(targets) == 0 {
		return nil, errors.New("no Go module of the workspace declares a fuzz target")
	}

	slices.SortFunc(targets, func(a, b target) int {
		return cmp.Or(strings.Compare(a.module, b.module),
			strings.Compare(a.pkg, b.pkg), strings.Compare(a.name, b.name))
	})

	return targets, nil
}

// place returns the module file is in, the nearest above it of modules, and its
// package's directory there, unless it is in none or in a testdata directory.
func place(file string, modules []string) (module, pkg string, ok bool) {
	for dir := path.Dir(file); ; dir = path.Dir(dir) {
		switch {
		case path.Base(dir) == "testdata":
			return "", "", false
		case slices.Contains(modules, dir):
			return dir, path.Clean(strings.TrimPrefix(path.Dir(file)[len(dir):], "/")), true
		case dir == ".":
			return "", "", false
		}
	}
}

// trial is what fuzzing a target came to.
type trial struct {
	target

	// elapsed is how long go test says it was fuzzed for, inputs how many inputs it
	// was given, and reached how many of them reached code none before them had.
	elapsed string
	inputs  int
	reached int
	// found is what go test printed of the input the target failed on, and the
	// input, or nothing.
	found string
}

// What go test prints of an input a target fails on: one it made, which it writes to a
// file it names, and one it was given, a seed or one its cache kept.
var (
	written = regexp.MustCompile(`(?m)^\s*Failing input written to (\S+)$`)
	given   = regexp.MustCompile(`(?m)^failure while testing seed corpus entry: `)
)

// shrink bounds how long go test tries to shorten an input. It shortens each that
// reaches new code too, by default for up to a minute, which leaves little of a short
// run to try others in.
const shrink = "-fuzzminimizetime=100x"

// try fuzzes t for each, in g, whose directory is its module's.
func try(ctx context.Context, g *gotool.Golang, t target, each string) (trial, error) {
	args := []string{
		"-race=false", "-run=^$", "-fuzz=^" + t.name + "$", "-fuzztime=" + each, shrink,
		pattern(t.pkg),
	}
	ran := tested(g, args)

	_, r, err := goTest(ctx, ran, args)
	if err != nil {
		return trial{}, err
	}

	stdout, err := ran.Stdout(ctx)
	if err != nil {
		return trial{}, err
	}

	tried, err := trialOf(stdout)
	if err != nil {
		return trial{}, err
	}

	tried.target = t

	if len(r.Results) == 0 {
		if tried.inputs == 0 {
			return trial{}, errors.New("go test passed and gave it no input")
		}

		return tried, nil
	}

	message := *r.Results[0].Message.Text

	file := written.FindStringSubmatch(message)
	if file == nil {
		if !given.MatchString(message) {
			// It did not build, or ended with no input to blame.
			return trial{}, errors.New(message)
		}

		tried.found = message

		return tried, nil
	}

	input, err := ran.File(path.Join(t.pkg, file[1])).Contents(ctx)
	if err != nil {
		return trial{}, fmt.Errorf("read the failing input: %w", err)
	}

	tried.found = message + "\n" + path.Join(t.module, t.pkg, file[1]) + ":\n" + input

	return tried, nil
}

// progress is the line go test prints as it fuzzes, every few seconds and at the end:
// for how long, how many inputs it tried, and how many it kept.
var progress = regexp.MustCompile(
	`^fuzz: elapsed: (\S+), execs: (\d+) \(\d+/sec\), new interesting: (\d+) `)

// trialOf returns what the last progress of stream, go test -json's output for one
// target, says, and nothing of one that says none.
func trialOf(stream string) (trial, error) {
	var last trial

	for line := range strings.Lines(stream) {
		var e event

		if strings.TrimSpace(line) == "" {
			continue
		}

		if err := json.Unmarshal([]byte(line), &e); err != nil {
			return trial{}, fmt.Errorf("read go test's events: %q: %w", line, err)
		}

		said := progress.FindStringSubmatch(e.Output)
		if said == nil {
			continue
		}

		inputs, err := strconv.Atoi(said[2])
		if err != nil {
			return trial{}, fmt.Errorf("read how many inputs go test tried: %w", err)
		}

		reached, err := strconv.Atoi(said[3])
		if err != nil {
			return trial{}, fmt.Errorf("read how many inputs go test kept: %w", err)
		}

		last = trial{elapsed: said[1], inputs: inputs, reached: reached}
	}

	return last, nil
}

// table returns a Markdown table of trials.
func table(trials []trial) string {
	var b strings.Builder

	b.WriteString("| Target | Fuzzed for | Inputs | Reached new code |\n| :-- | --: | --: | --: |\n")

	for _, t := range trials {
		fmt.Fprintf(&b, "| `%s` | %s | %d | %d |\n", t.target, t.elapsed, t.inputs, t.reached)
	}

	return b.String()
}

// pattern returns pkg, a directory relative to the module's, as go test takes
// it: ./ before it, or . for the module's own directory.
func pattern(pkg string) string {
	if pkg == "." {
		return pkg
	}

	return "./" + pkg
}
