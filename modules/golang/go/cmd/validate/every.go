// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/doc"
	"go/parser"
	"go/token"
	"io"
	"maps"
	"path"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	gotool "dagger/go-validate/internal/dagger/clients/golang"
)

// fuzzPrefix starts the name of a fuzz target.
const fuzzPrefix = "Fuzz"

// declared returns the tests the module's packages declare that go test starts,
// by package. go test's own list, -list, does not serve: a TestMain that exits
// before it runs the tests exits before it lists them too.
func (m *GoModule) declared(ctx context.Context, g *gotool.Golang) ([]key, error) {
	// The race detector is a build constraint, so the files are those of the
	// short run, which has it on.
	listed, err := g.WithCtr(g.Ctr().WithEnvVariable("CGO_ENABLED", "1")).
		List().WithExec([]string{"-race", "./..."}).Stdout(ctx)
	if err != nil {
		return nil, fmt.Errorf("list the test files: %w", err)
	}

	files, err := testFiles(listed)
	if err != nil {
		return nil, err
	}

	module := m.Source.Directory(m.Path)

	var tests []key

	for _, f := range files {
		contents, err := module.File(f.path).Contents(ctx)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", f.path, err)
		}

		names, err := testsIn(f.path, contents)
		if err != nil {
			return nil, err
		}

		for _, name := range names {
			tests = append(tests, key{f.pkg, name})
		}
	}

	slices.SortFunc(tests, key.compare)

	return tests, nil
}

// testFile is a test file of a package that go test builds.
type testFile struct {
	// pkg is the package's import path.
	pkg string
	// path is the file's, relative to the module's directory.
	path string
}

// testFiles returns the test files of listed, go list -json's output for
// packages of one module: those the build constraints leave in.
func testFiles(listed string) ([]testFile, error) {
	var files []testFile

	for decoder := json.NewDecoder(strings.NewReader(listed)); ; {
		var pkg struct {
			ImportPath string `json:"ImportPath"`
			Module     struct {
				Path string `json:"Path"`
			} `json:"Module"`
			TestGoFiles  []string `json:"TestGoFiles"`
			XTestGoFiles []string `json:"XTestGoFiles"`
		}

		err := decoder.Decode(&pkg)
		if errors.Is(err, io.EOF) {
			return files, nil
		}

		if err != nil {
			return nil, fmt.Errorf("read go list -json: %w", err)
		}

		dir := strings.TrimPrefix(strings.TrimPrefix(pkg.ImportPath, pkg.Module.Path), "/")
		for _, name := range slices.Concat(pkg.TestGoFiles, pkg.XTestGoFiles) {
			files = append(files, testFile{pkg: pkg.ImportPath, path: path.Join(dir, name)})
		}
	}
}

// testsIn returns the tests of the Go test file name, which holds contents, that
// go test starts: its tests and fuzz targets, and its examples that say what
// they print. go test only compiles any other example, and starts no benchmark
// unless it is asked to.
func testsIn(name, contents string) ([]string, error) {
	file, err := parser.ParseFile(token.NewFileSet(), name, contents,
		parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return nil, fmt.Errorf("read the tests of %s: %w", name, err)
	}

	var names []string

	for _, d := range file.Decls {
		f, ok := d.(*ast.FuncDecl)
		if ok && f.Recv == nil && (tests(f, "Test", "T") || tests(f, fuzzPrefix, "F")) {
			names = append(names, f.Name.Name)
		}
	}

	for _, e := range doc.Examples(file) {
		if e.Output != "" || e.EmptyOutput {
			names = append(names, "Example"+e.Name)
		}
	}

	return names, nil
}

// tests reports whether f is a function go test starts as prefix's: named
// prefix, and then nothing or anything but a lower case letter, with one
// parameter, a pointer to the type arg of package testing. It is the rule of go
// test's own, which leaves TestMain out by its parameter.
func tests(f *ast.FuncDecl, prefix, arg string) bool {
	rest, ok := strings.CutPrefix(f.Name.Name, prefix)
	if first, _ := utf8.DecodeRuneInString(rest); !ok || unicode.IsLower(first) {
		return false
	}

	params := f.Type.Params.List
	if f.Type.TypeParams != nil || len(params) != 1 || len(params[0].Names) > 1 {
		return false
	}

	pointer, ok := params[0].Type.(*ast.StarExpr)
	if !ok {
		return false
	}

	switch t := pointer.X.(type) {
	case *ast.Ident:
		return t.Name == arg
	case *ast.SelectorExpr:
		return t.Sel.Name == arg
	default:
		return false
	}
}

// missed returns a result for each test that did not run, where packages and
// tests are how each package and each test ended in every one of reports: one
// that was skipped and maySkip does not name, with what it printed, and one of
// declared that never started, in a package that passed. In one that failed, the
// failure is why. A fuzz target skips the seed inputs it has no use for, so
// those are none. It returns one too for each test of packages that maySkip
// names and that was not skipped, so the list holds only what it must.
func missed(
	declared []key, maySkip []string, packages map[string]string, tests map[key]string,
	reports []report,
) []*sarif.Result {
	var (
		found  []*sarif.Result
		needed = map[string]bool{}
	)

	for _, t := range slices.SortedFunc(maps.Keys(tests), key.compare) {
		seed := strings.HasPrefix(t.test, fuzzPrefix) && strings.Contains(t.test, "/")

		switch name := t.pkg + "." + t.test; {
		case tests[t] != actionSkip || seed:
		case slices.Contains(maySkip, name):
			needed[name] = true
		default:
			found = append(found, result(ruleSkippedTest, t.pkg, t.test, printed(t, reports)))
		}
	}

	for _, t := range declared {
		if _, started := tests[t]; !started && packages[t.pkg] == actionPass {
			found = append(found, result(ruleUnstartedTest, t.pkg, t.test,
				[]string{"go test never started it, though its package passed"}))
		}
	}

	for _, p := range slices.Sorted(maps.Keys(packages)) {
		for _, name := range maySkip {
			test, of := strings.CutPrefix(name, p+".")
			if of && !needed[name] && packages[p] == actionPass {
				found = append(found, result(ruleVainException, p, test,
					[]string{"maySkip names it, and it was not skipped: drop it from the list"}))
			}
		}
	}

	return found
}

// printed returns what t, a test that was skipped, printed in one of reports.
func printed(t key, reports []report) []string {
	for i := range reports {
		if out, ok := reports[i].Skips[t]; ok {
			return out
		}
	}

	return nil
}
