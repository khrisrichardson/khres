// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package leaks finds the Go packages that start goroutines and whose tests do not
// fail when one is left running, in any tree.
package leaks

import (
	"context"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
)

// RuleUnchecked is the rule of a package whose tests do not look for goroutines
// left running.
const RuleUnchecked = "goroutine-leaks-unchecked"

const (
	// testSuffix ends the name of a file of tests.
	testSuffix = "_test.go"
	// verify is goleak's function that ends a package's tests by looking for
	// goroutines left running.
	verify = "VerifyTestMain"
	// candidates matches each line that may start a goroutine or call verify; the
	// file's syntax says whether it does.
	candidates = `(^|[\s{;:])go (func\b|[\w.\[\], ]+\()|\.Go\(|\b` + verify + `\(`
)

// Inputs are the files Check reads: the Go files.
var Inputs = []string{"**/*.go"}

// Check is the check that the tests of each package that starts goroutines fail
// when one is left running.
var Check = &checks.Check{
	Name:  "validate goroutine-leaks",
	Files: model.Files{Inputs: Inputs},
	Judge: func(ctx context.Context, place checks.Place) (*checks.Judgment, error) {
		judged, found, err := Unchecked(ctx, place.Tree)
		if err != nil {
			return nil, err
		}

		return &checks.Judgment{Kind: outcome.KindDirectory, Examined: judged, Found: found}, nil
	},
}

// Unchecked returns the directory of each package of source that has tests and
// starts goroutines, and a finding for each whose tests do not end with goleak's
// VerifyTestMain. It judges what is written by hand: not what is generated, nor
// what a testdata directory holds.
func Unchecked(
	ctx context.Context, source tree.Tree,
) (judged []string, found []checks.Finding, err error) {
	starts, verifies, err := calls(ctx, source)
	if err != nil {
		return nil, nil, err
	}

	for _, dir := range slices.Sorted(maps.Keys(starts)) {
		tests, err := source.Glob(ctx, path.Join(tree.Exactly(dir), "*"+testSuffix))
		if err != nil {
			return nil, nil, fmt.Errorf("find the tests of %s: %w", dir, err)
		}

		if len(tests) == 0 {
			continue
		}

		judged = append(judged, dir)

		if !verifies[dir] {
			found = append(found, checks.Finding{
				URI: dir, Rule: RuleUnchecked,
				Message: starts[dir] + " starts a goroutine, and no test fails when one is " +
					"left running: call goleak." + verify + " from the package's TestMain",
			})
		}
	}

	return judged, found, nil
}

// calls returns, by directory, the first file of each package of source that starts a
// goroutine outside its tests, and the packages whose tests call verify.
func calls(
	ctx context.Context, source tree.Tree,
) (starts map[string]string, verifies map[string]bool, err error) {
	matches, err := source.Search(ctx, candidates, Inputs)
	if err != nil {
		return nil, nil, fmt.Errorf("find what may start a goroutine: %w", err)
	}

	starts, verifies = map[string]string{}, map[string]bool{}

	last := ""

	for _, match := range matches {
		file := match.File
		if file == last || slices.Contains(strings.Split(file, "/"), "testdata") {
			continue
		}

		last = file

		contents, err := source.Contents(ctx, file)
		if err != nil {
			return nil, nil, err
		}

		parsed, err := parser.ParseFile(token.NewFileSet(), file, contents, parser.ParseComments)
		if err != nil {
			return nil, nil, fmt.Errorf("parse %s: %w", file, err)
		}

		dir := path.Dir(file)

		switch {
		case ast.IsGenerated(parsed):
		case strings.HasSuffix(file, testSuffix):
			verifies[dir] = verifies[dir] || holds(parsed, verifiesLeaks)
		case starts[dir] == "" && holds(parsed, startsGoroutine):
			starts[dir] = file
		}
	}

	return starts, verifies, nil
}

// holds reports whether is holds of any node of file.
func holds(file *ast.File, is func(ast.Node) bool) bool {
	for node := range ast.Preorder(file) {
		if is(node) {
			return true
		}
	}

	return false
}

// startsGoroutine reports whether node starts a goroutine: a go statement, or a
// statement that calls a method Go with what to run, as errgroup's Group and sync's
// WaitGroup have. Those return nothing, so a Go whose result is used is another.
func startsGoroutine(node ast.Node) bool {
	switch statement := node.(type) {
	case *ast.GoStmt:
		return true
	case *ast.ExprStmt:
		call, ok := statement.X.(*ast.CallExpr)

		return ok && len(call.Args) == 1 && selects(call, "Go")
	}

	return false
}

// verifiesLeaks reports whether node calls goleak's VerifyTestMain.
func verifiesLeaks(node ast.Node) bool {
	call, ok := node.(*ast.CallExpr)

	return ok && selects(call, verify)
}

// selects reports whether call calls a method, or a package's function, called name.
func selects(call *ast.CallExpr, name string) bool {
	selector, ok := call.Fun.(*ast.SelectorExpr)

	return ok && selector.Sel.Name == name
}
