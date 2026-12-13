// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package declared

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/ownership"
	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/workspace"
)

// libraryDir is the workspace package's directory in the workspace.
const libraryDir = "toolchains/dagger/dagger/pkg/workspace"

// declaring is a module whose generators declare their Files every way
// Declared reads, and one way it does not.
var declaring = map[string]string{
	"cmd/x/go.mod": "module example.com/x\n",
	"cmd/x/main.go": `package main

import (
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/workspace"

	"example.com/x/pkg/names"
)

const lock = "lock.json"

var manifests = []string{"**/*.yaml"}

var pinsFiles = workspace.Files{
	Reads:   slices.Concat(manifests, names.Reads, workspace.GoModFiles),
	Network: true,
	Writes: []workspace.Output{
		{Kind: workspace.Shared, Paths: manifests, Part: workspace.SourceSetters()},
		{Kind: workspace.Exclusive, InModule: true, Paths: []string{lock}},
		{
			Kind:  workspace.Shared,
			Paths: []string{workspace.Toolchains + "/*/README.md"},
			Part:  workspace.Regions("a", "b"),
		},
	},
}

var projectReadmesFiles = workspace.Files{Reads: workspace.AllFiles}

var badFiles = workspace.Files{Reads: strings.Fields("a b")}
`,
	"cmd/x/pkg/names/names.go": `package names

var Reads = append([]string{"x/**"}, "y/**")
`,
}

// declaringRead reads a file of declaring, or of the workspace package's
// source.
func declaringRead(file string) (string, error) {
	if contents, ok := declaring[file]; ok {
		return contents, nil
	}

	if rel, ok := strings.CutPrefix(file, path.Dir(libraryDir)+"/"); ok {
		b, err := fs.ReadFile(os.DirFS(".."), rel)

		return string(b), err
	}

	return "", fs.ErrNotExist
}

// declaringList lists the Go files of dir in declaring, or of the workspace
// package.
func declaringList(dir string) ([]string, error) {
	if dir == libraryDir {
		entries, err := os.ReadDir("../workspace")

		var names []string

		for _, e := range entries {
			if strings.HasSuffix(e.Name(), ".go") {
				names = append(names, e.Name())
			}
		}

		return names, err
	}

	var names []string

	for file := range declaring {
		if path.Dir(file) == dir && strings.HasSuffix(file, ".go") {
			names = append(names, path.Base(file))
		}
	}

	slices.Sort(names)

	return names, nil
}

var declaringMods = []string{"cmd/x/go.mod", path.Join(path.Dir(libraryDir), "go.mod")}

// declared reads each generator's Files from source: constants, variables of
// its package and of others, joined, and its outputs in its module placed.
func TestDeclared(t *testing.T) {
	got, err := declared(declaringRead, declaringList, declaringMods, map[string]string{
		xPins:               xDir,
		"x/project-readmes": xDir,
		"x/undeclared":      xDir,
	})
	if err != nil {
		t.Fatal(err)
	}

	want := ownership.Generators{
		xPins: {
			Reads:   []string{"**/*.yaml", "x/**", "y/**", workspace.GoMods, workspace.GoSums},
			Network: true,
			Writes: []workspace.Output{{
				Kind: workspace.Shared, Paths: []string{"**/*.yaml"}, Part: workspace.SourceSetters(),
			}, {
				Kind: workspace.Exclusive, Paths: []string{"cmd/x/lock.json"},
			}, {
				Kind: workspace.Shared, Paths: []string{"toolchains/*/README.md"},
				Part: workspace.Regions("a", "b"),
			}},
		},
		"x/project-readmes": {Reads: workspace.AllFiles},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("declared =\n%#v\nwant\n%#v", got, want)
	}
}

// declared refuses a declaration it cannot read without running it.
func TestDeclaredRefuses(t *testing.T) {
	_, err := declared(declaringRead, declaringList, declaringMods, map[string]string{
		"x/bad": xDir,
	})
	if err == nil || !strings.Contains(err.Error(), "calls what a declaration may not") {
		t.Errorf("declared = %v, want a call it may not make", err)
	}

	_, err = declared(declaringRead, declaringList, declaringMods, map[string]string{
		"pins": xDir,
	})
	if err == nil {
		t.Error("declared took a name with no module")
	}

	_, err = declared(declaringRead, func(string) ([]string, error) {
		return nil, fs.ErrNotExist
	}, declaringMods, map[string]string{xPins: xDir})
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("declared = %v, want the listing's error", err)
	}
}

// Every output kind and Part constructor of the workspace package is a builtin,
// so a declaration may use each.
func TestBuiltins(t *testing.T) {
	fset := token.NewFileSet()

	entries, err := os.ReadDir("../workspace")
	if err != nil {
		t.Fatal(err)
	}

	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}

		file, err := parser.ParseFile(fset, path.Join("../workspace", e.Name()), nil,
			parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}

		for _, name := range partsAndKinds(file) {
			if _, ok := builtins[name]; !ok {
				t.Errorf("%s declares %s, which builtins leaves out", e.Name(), name)
			}
		}
	}
}

// partsAndKinds returns the exported functions of file that return a Part,
// and its constants of type OutputKind.
func partsAndKinds(file *ast.File) []string {
	var names []string

	for _, d := range file.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			if returnsPart(d) {
				names = append(names, d.Name.Name)
			}
		case *ast.GenDecl:
			names = append(names, outputKinds(d)...)
		}
	}

	return names
}

// returnsPart reports whether d is an exported function, not a method, that
// returns a Part and nothing else.
func returnsPart(d *ast.FuncDecl) bool {
	res := d.Type.Results
	if d.Recv != nil || !d.Name.IsExported() || res == nil || len(res.List) != 1 {
		return false
	}

	id, ok := res.List[0].Type.(*ast.Ident)

	return ok && id.Name == "Part"
}

// outputKinds returns the constants d declares of type OutputKind: those of a
// spec that names the type, and those of the specs with no type that follow
// it, which repeat it.
func outputKinds(d *ast.GenDecl) []string {
	if d.Tok != token.CONST {
		return nil
	}

	var names []string

	kinds := false

	for _, s := range d.Specs {
		vs, ok := s.(*ast.ValueSpec)
		if !ok {
			continue
		}

		if id, isIdent := vs.Type.(*ast.Ident); isIdent {
			kinds = id.Name == "OutputKind"
		}

		if kinds {
			for _, n := range vs.Names {
				names = append(names, n.Name)
			}
		}
	}

	return names
}

// filesVar names a function's Files from Dagger's name for it.
func TestFilesVar(t *testing.T) {
	for fn, want := range map[string]string{
		"pins":            "pinsFiles",
		"project-readmes": "projectReadmesFiles",
		"a-b-c":           "aBCFiles",
		"modules/lint":    "modulesLintFiles",
	} {
		if got := filesVar(fn); got != want {
			t.Errorf("filesVar(%q) = %q, want %q", fn, got, want)
		}
	}
}
