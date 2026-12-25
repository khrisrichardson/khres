// Package main is a Dagger module that checks the workspace's Go modules with
// the Go toolchain: their tests, with the race detector but for long ones, a
// reason beside every replace directive, and the go directive of each library
// module. It fuzzes their fuzz targets too, when it is asked to.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"

	"dagger.io/dagger/core"
	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/collection"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"

	"dagger/go-validate/internal/dagger"
	gotool "dagger/go-validate/internal/dagger/clients/golang"
)

// GoValidate checks the workspace's Go modules with the Go toolchain.
type GoValidate struct {
	// EveryTest is whether a test that did not run is a finding.
	EveryTest bool
	// MaySkip are the tests that may skip all the same.
	MaySkip []string
}

// New returns the checks.
func New(
	// Whether modules/test fails when a test was skipped, or never started. A
	// skip can be right, as of a test for another operating system, so by
	// default only the report says.
	// +optional
	everyTest bool,
	// The tests that may skip all the same, each as its package's import path,
	// a dot and its name, such as example.com/app/integration.TestCluster. One
	// that no longer skips is a finding.
	// +optional
	maySkip []string,
) *GoValidate {
	return &GoValidate{EveryTest: everyTest, MaySkip: maySkip}
}

// modulesFiles is what the tests of each Go module with a test read: the module's Go
// packages, those of the modules it replaces, and every file of its own
// module, which its tests may open as they run, as module.Tests finds them. A
// test that opens a file outside its own module finds nothing there.
var modulesFiles = declaration.Files{Collection: module.Tests}

// Modules returns the workspace's Go modules with a test file, each tested by a
// check of its own that holds the files its tests read. A module without one is
// not listed, since its check would run nothing and pass.
func (v *GoValidate) Modules(ctx context.Context, ws *dagger.Workspace) (*GoModules, error) {
	paths, root, err := collection.Root(ctx, ws, modulesFiles)
	if err != nil {
		return nil, err
	}

	return &GoModules{
		Paths: paths, Root: root, EveryTest: v.EveryTest, MaySkip: v.MaySkip,
	}, nil
}

// GoModules are the workspace's Go modules with a test file, keyed by directory.
// +collection
type GoModules struct {
	// Paths are the modules' directories, relative to the workspace.
	// +keys
	Paths []string
	// Root holds what any module's tests may read.
	Root *dagger.Directory
	// EveryTest is whether a test that did not run is a finding.
	EveryTest bool
	// MaySkip are the tests that may skip all the same.
	MaySkip []string
}

// Module returns the Go module at path.
// +get
func (m *GoModules) Module(ctx context.Context, path string) (*GoModule, error) {
	source, err := collection.Source(ctx, m.Root, modulesFiles, path)
	if err != nil {
		return nil, err
	}

	return &GoModule{
		Path: path, Source: source, EveryTest: m.EveryTest, MaySkip: m.MaySkip,
	}, nil
}

// GoModule is one Go module, with the files its tests read. It is not named
// Module, which is Dagger's own type.
type GoModule struct {
	// Path is the module's directory, relative to the workspace.
	Path string
	// Source holds the module's Go packages, those of the modules it
	// replaces, and every file of its own module.
	Source *dagger.Directory
	// EveryTest is whether a test that did not run is a finding.
	EveryTest bool
	// MaySkip are the tests that may skip all the same.
	MaySkip []string
}

// Test fails when a test fails in the Go module, or its tests could not run.
//
// The tests run with the race detector and -short, and fuzz targets run their
// seed inputs. A test that skips itself under -short is a long one, and the
// race detector multiplies a long test's cost several times over, so each
// package with one also runs whole, without the race detector, beside the
// short run.
//
// Each run is a fresh one: go test never answers from its own cache.
//
// Each package's tests run in a random order, so one that needs another to have
// run before it fails. The seed comes from the source, so the same source always
// runs in the same order, and each change to it in another. A failing test says
// the seed.
//
// The modules it needs are fetched before, by a step that holds none of its
// source, and go test downloads none: one missing is a run that could not run.
//
// Its receipt is read from go test -json's events: what it examined is the
// packages go test reported on, and what it found is each failing test, each
// package whose test binary did not build, and each package that failed with
// neither. go test exits 1 when it finds something, so any other non-zero
// status, or 1 with nothing found, is a run that could not run, never a pass.
//
// With everyTest it also finds each test that every run of its package skipped,
// unless maySkip names it, each that maySkip names in vain, and each one a
// package that passed declares and never started, as when its TestMain exits
// early.
// +check
func (m *GoModule) Test(ctx context.Context) error {
	run := m.testRun(ctx, "")
	outcome.Record(ctx, run)

	return outcome.Err(run)
}

// TestReport returns the SARIF 2.1.0 log of the run Test judges, however it
// ended: clean, with findings, or could not run, which only its invocation's
// executionSuccessful tells apart. A check that passes returns nothing, so this
// is where a caller reads what a clean one examined: each package go test
// reported on, by its import path.
//
// A package passes when it ran none of its tests, so each says more in its
// properties: ended is pass, fail or skip, which is one without test files, and
// tests lists the tests that started, subtests too, by how each ended: pass,
// fail, skip or unfinished. A test the short run skips and the long one runs
// ended as it did in the long one. A test that never started is not listed.
// With everyTest it is a result. The run's shuffle property is the seed of the
// order the tests ran in.
func (m *GoModule) TestReport(
	ctx context.Context,
	// A value made for this one run. The tests run again for a new one, and the
	// report repeats it, as the nonce of its run's properties, so a report
	// that does is not an earlier run's.
	// +optional
	nonce string,
) (*core.File, error) {
	run := m.testRun(ctx, nonce)
	outcome.Repeat(run, nonce)

	log, err := outcome.Log(run)
	if err != nil {
		return nil, err
	}

	return core.NewFile("test.sarif", log), nil
}

// testRun returns the receipt of a run of the module's tests, however it ended,
// whose tests are given nonce when the caller made one.
func (m *GoModule) testRun(ctx context.Context, nonce string) *sarif.Run {
	g := gotool.New(gotool.GolangOpts{Source: m.Source}).WithWorkDir(m.Path)
	g = g.WithModules(g.Modules())

	// After the modules are fetched, which a new nonce leaves cached.
	g = g.WithCtr(declaration.WithNonce(g.Ctr(), nonce))

	version, err := g.Pinned(ctx)
	run := outcome.NewRun("go test", version)

	if err == nil {
		err = m.tests(ctx, g, run)
	}

	if err != nil {
		// A guard's error path is never a pass: what failed is why it could
		// not run, and the receipt says so.
		outcome.Failed(run, declaration.Explain(err))
	}

	return run
}

// fresh has go test run each test, rather than answer for a package from its
// cache, which outlives a run here, and say so only in a line of output.
const fresh = "-count=1"

// tests runs the module's tests, the short run and the long one beside it,
// into run: the packages they report on, what they find, and the highest
// status either exits with. It returns why they could not run, if they could
// not.
func (m *GoModule) tests(ctx context.Context, g *gotool.Golang, run *sarif.Run) error {
	long, err := longPackages(ctx, m.Source.Directory(m.Path))
	if err != nil {
		return err
	}

	proxy, err := g.Ctr().EnvVariable(ctx, "GOPROXY")
	if err != nil {
		return err
	}

	digest, err := m.Source.Digest(ctx)
	if err != nil {
		return err
	}

	order := seed(digest)
	outcome.Property(run, shuffleProperty, order)

	runs := [][]string{{fresh, shuffleFlag + order, "-short", "./..."}}
	if len(long) > 0 {
		runs = append(runs, append([]string{fresh, shuffleFlag + order, "-race=false"}, long...))
	}

	var (
		codes   = make([]int, len(runs))
		reports = make([]report, len(runs))
		errs    = make([]error, len(runs))
		wg      sync.WaitGroup
	)

	for i, args := range runs {
		wg.Go(func() {
			codes[i], reports[i], errs[i] = goTest(ctx, tested(g, args), args)

			if errs[i] == nil {
				errs[i] = unfetched(reports[i], proxy)
			}

			repeatable(reports[i].Results, order)
		})
	}

	wg.Wait()

	invocation := run.Invocations[0].WithExitCode(slices.Max(codes))

	packages, tests := gather(run, reports)

	err = errors.Join(errs...)
	if err != nil {
		return err
	}

	if m.EveryTest {
		declared, err := m.declared(ctx, g)
		if err != nil {
			return err
		}

		run.Results = append(run.Results, missed(declared, m.MaySkip, packages, tests, reports)...)
	}

	invocation.WithExecutionSuccessful(true)

	return nil
}

// The properties of a package's artifact: how it ended, and its tests by how
// each ended.
const (
	endedProperty = "ended"
	testsProperty = "tests"
)

// gather records reports in run: each package they report on as an
// artifact, with how it and its tests ended, and what each found. Once go
// test's events are read in full its results are determined, so a run where
// every test passes has an empty list of them, not a null one, which the
// outcome package reads as not yet determined. It returns how each package and
// each test ended in all the runs.
func gather(
	run *sarif.Run, reports []report,
) (packages map[string]string, tests map[key]string) {
	run.Results = []*sarif.Result{}
	packages, tests = map[string]string{}, map[key]string{}

	for _, r := range reports {
		for p, how := range r.Ended {
			packages[p] = combined(packages[p], how)
		}

		for t, how := range r.Tests {
			tests[t] = combined(tests[t], how)
		}

		outcome.Reported(run, outcome.KindGoPackage, r.Packages...)
		run.Results = append(run.Results, r.Results...)
	}

	listed := map[string]map[string][]string{}

	for _, t := range slices.SortedFunc(maps.Keys(tests), key.compare) {
		if listed[t.pkg] == nil {
			listed[t.pkg] = map[string][]string{}
		}

		listed[t.pkg][tests[t]] = append(listed[t.pkg][tests[t]], t.test)
	}

	for p, how := range packages {
		properties := run.AddDistinctArtifact(p).Properties.Add(endedProperty, how)
		if len(listed[p]) > 0 {
			properties.Add(testsProperty, listed[p])
		}
	}

	return packages, tests
}

// failingExitCode is the status go test exits with when a test fails or a
// test binary does not build.
const failingExitCode = 1

// tested returns the container g ran go test -json in with args, however it exited.
func tested(g *gotool.Golang, args []string) *core.Container {
	return g.Test().WithExec(append([]string{"-json"}, args...)).
		Container(gotool.GolangCommandContainerOpts{Expect: dagger.ReturnTypeAny})
}

// goTest returns the exit status of ran, as tested returns it for args, and the
// report its events give, and why it could not run, if it could not: 0 with
// nothing found is clean, failingExitCode with something found is findings,
// and anything else could not run, with what it printed on stderr as the
// reason.
func goTest(ctx context.Context, ran *core.Container, args []string) (int, report, error) {
	code, err := ran.ExitCode(ctx)
	if err != nil {
		return code, report{}, err
	}

	stdout, err := ran.Stdout(ctx)
	if err != nil {
		return code, report{}, err
	}

	r, err := read(stdout)
	if err != nil {
		return code, r, err
	}

	if code != 0 && (code != failingExitCode || len(r.Results) == 0) {
		stderr, serr := ran.Stderr(ctx)

		return code, r, fmt.Errorf("go test %s exited %d with %d results: %s",
			strings.Join(args, " "), code, len(r.Results), reason(stderr, serr, stdout))
	}

	if code == 0 && len(r.Results) > 0 {
		return code, r, fmt.Errorf("go test %s exited 0 with %d results",
			strings.Join(args, " "), len(r.Results))
	}

	return code, r, nil
}

// unfetched returns an error when a package of r did not build for want of a
// module that proxy, the GOPROXY go test ran with, does not have, which go test
// reports as it does code that does not compile. The error is what the go
// command said, which names the module.
func unfetched(r report, proxy string) error {
	for _, result := range r.Results {
		if *result.RuleID != ruleBuildFailure {
			continue
		}

		for line := range strings.Lines(*result.Message.Text) {
			if strings.Contains(line, ": reading "+proxy+"/") {
				return fmt.Errorf("a module was not fetched: %s", strings.TrimSpace(line))
			}
		}
	}

	return nil
}

// reasonLines is how many of go test's last lines on stdout reason gives when
// it printed nothing on stderr.
const reasonLines = 20

// reason returns why go test could not run, from what it printed: its stderr,
// or, when that is empty, the last reasonLines lines of its events on stdout,
// so a run that fails with neither leaves a reason to read. serr is the error
// reading stderr, which is the reason when there is one.
func reason(stderr string, serr error, stdout string) string {
	if serr != nil {
		return fmt.Sprintf("its stderr could not be read: %v", serr)
	}

	if text := strings.TrimSpace(stderr); text != "" {
		return text
	}

	lines := strings.Split(strings.TrimSpace(stdout), "\n")
	if len(lines) == 1 && lines[0] == "" {
		return "it printed nothing on stderr or stdout"
	}

	return "it printed nothing on stderr; its last events on stdout:\n" +
		strings.Join(lines[max(0, len(lines)-reasonLines):], "\n")
}
