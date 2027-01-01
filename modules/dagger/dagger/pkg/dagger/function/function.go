// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package function lists the functions of a workspace's Dagger modules that
// are marked as checks or as generators, and says where each is declared, for a
// document that describes them.
//
// Dagger names a function by its path, such as my-module/my-check, and gives
// no source location, so Declarations reads the Go of a module for one. A
// module in another language has none.
//
// It rests on dagger/name and dagger/skip, and on the engine's tree package.
package function

import (
	"context"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strings"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/name"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/skip"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// The directives Dagger marks functions with.
const (
	Check    = "check"
	Generate = "generate"
)

// StaleSuffix ends the name of a generator's stale check, which Dagger lists
// below the generator.
const StaleSuffix = "/stale"

// Function is a function of a workspace's module.
type Function struct {
	// Name is the function's path, the module's name first, as Dagger prints
	// it.
	Name string
	// Summary is the first line of the function's doc.
	Summary string
}

// Module returns the name of the module f is of.
func (f Function) Module() string {
	module, _, _ := strings.Cut(f.Name, "/")

	return module
}

// Marked returns the functions of artifacts marked with directive, Check or
// Generate, sorted by name, with those of skipped, which Dagger leaves out of
// artifacts: what a module holds does not depend on what one workspace runs.
// The items of a collection share one check, which is listed once.
func Marked(
	ctx context.Context, artifacts *core.Artifacts, skipped []skip.Function, directive string,
) ([]Function, error) {
	items, err := artifacts.FilterDirectives([]string{directive}).Items(ctx)
	if err != nil {
		return nil, fmt.Errorf("list %s functions: %w", directive, err)
	}

	listed := make([]Function, 0, len(items))

	for i := range items {
		segments, err := items[i].Path(ctx)
		if err != nil {
			return nil, err
		}

		description, err := items[i].Description(ctx)
		if err != nil {
			return nil, err
		}

		listed = append(listed, Function{strings.Join(segments, "/"), summary(description)})
	}

	return withSkipped(listed, skipped, directive), nil
}

// summary returns the first line of description.
func summary(description string) string {
	first, _, _ := strings.Cut(strings.TrimSpace(description), "\n")

	return first
}

// withSkipped returns listed, the functions with directive that Dagger lists,
// with each function of skipped that the workspace skips whole for that
// directive's action, sorted by name. A check or a generator directive names
// its action, as check.skip and generate.skip do. A skip of a path below a
// function, such as a generator's stale check, leaves the function listed. A
// generator skipped whole is skipped with its stale check, which the checks
// then list too.
func withSkipped(listed []Function, skipped []skip.Function, directive string) []Function {
	out := slices.Clone(listed)

	for _, f := range skipped {
		if strings.Contains(f.Name, "/") {
			continue
		}

		path := f.Module + "/" + f.Name

		switch {
		case f.Action == directive:
			out = append(out, Function{path, summary(f.Description)})
		case f.Action == Generate && directive == Check:
			out = append(out, Function{Name: path + StaleSuffix})
		}
	}

	slices.SortStableFunc(out, func(a, b Function) int { return strings.Compare(a.Name, b.Name) })

	return slices.CompactFunc(out, func(a, b Function) bool { return a.Name == b.Name })
}

// Location is where a function is declared: its file, from the workspace's
// root, and the line its func keyword is on.
type Location struct {
	File string
	Line int
	// receiver is the type the method is declared on.
	receiver string
}

// Declarations finds where the functions of a workspace's modules are declared,
// reading each module once.
type Declarations struct {
	source  tree.Tree
	modules map[string]string
	read    map[string]map[string][]Location
}

// NewDeclarations returns the Declarations of source, the workspace's files,
// given the directory of each of its own modules, by name.
func NewDeclarations(source tree.Tree, modules map[string]string) *Declarations {
	return &Declarations{source, modules, map[string]map[string][]Location{}}
}

// Of returns where the function Dagger names function, such as my-module/lint,
// is declared, and false for one of a module that is not the workspace's own,
// or one it cannot find.
func (d *Declarations) Of(ctx context.Context, function string) (Location, bool, error) {
	module, rest, ok := strings.Cut(function, "/")
	if !ok {
		return Location{}, false, nil
	}

	dir, ok := d.modules[module]
	if !ok {
		return Location{}, false, nil
	}

	methods, err := d.in(ctx, dir)
	if err != nil {
		return Location{}, false, err
	}

	last := rest[strings.LastIndex(rest, "/")+1:]
	candidates := methods[strings.ReplaceAll(last, "-", "")]

	if !strings.Contains(rest, "/") {
		// A function of the module itself is a method of its main object.
		main := name.MainObject(module)

		i := slices.IndexFunc(candidates, func(l Location) bool { return l.receiver == main })
		if i < 0 {
			return Location{}, false, nil
		}

		return candidates[i], true, nil
	}
	// A function of a nested object is found only when one type declares a
	// method of its name: which type the path leads to is Dagger's to say.
	if len(candidates) != 1 {
		return Location{}, false, nil
	}

	return candidates[0], true, nil
}

// in returns where each method of the module in dir is declared, by its name
// folded to lower case. Only the module's own top-level Go files count: not
// its tests, nor the code the SDK generates.
func (d *Declarations) in(ctx context.Context, dir string) (map[string][]Location, error) {
	if methods, ok := d.read[dir]; ok {
		return methods, nil
	}

	files, err := d.source.Glob(ctx, strings.TrimPrefix(tree.Exactly(dir)+"/*.go", "./"))
	if err != nil {
		return nil, err
	}

	methods := map[string][]Location{}

	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") || strings.HasSuffix(file, ".gen.go") {
			continue
		}

		contents, err := d.source.Contents(ctx, file)
		if err != nil {
			return nil, err
		}

		if err := declared(file, contents, methods); err != nil {
			return nil, err
		}
	}

	d.read[dir] = methods

	return methods, nil
}

// declared adds to methods where file, with contents, declares each of its
// methods.
func declared(file, contents string, methods map[string][]Location) error {
	fset := token.NewFileSet()

	parsed, err := parser.ParseFile(fset, file, contents, parser.SkipObjectResolution)
	if err != nil {
		return fmt.Errorf("parse %s: %w", file, err)
	}

	for _, decl := range parsed.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv != nil {
			key := strings.ToLower(fn.Name.Name)
			methods[key] = append(methods[key], Location{
				File:     file,
				Line:     fset.Position(fn.Pos()).Line,
				receiver: receiver(fn.Recv.List[0].Type),
			})
		}
	}

	return nil
}

// receiver returns the name of a method's receiver type, T for *T.
func receiver(expr ast.Expr) string {
	if star, ok := expr.(*ast.StarExpr); ok {
		expr = star.X
	}

	if ident, ok := expr.(*ast.Ident); ok {
		return ident.Name
	}

	return ""
}
