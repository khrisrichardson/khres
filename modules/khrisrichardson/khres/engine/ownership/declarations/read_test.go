// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package declarations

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

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership"
)

// libraryDir is the declaration package's directory in the workspace.
const libraryDir = "modules/khrisrichardson/khres/engine/declaration"

// pkgDir is the directory of the library's Go module, from this package's.
const pkgDir = "../.."

// declaring is a module whose generators declare their Files every way
// Declared reads, and one way it does not.
var declaring = map[string]string{
	"cmd/x/go.mod": "module example.com/x\n",
	"cmd/x/main.go": `package main

import (
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/declarations"

	"example.com/x/pkg/names"
	"example.com/x/pkg/parts"
)

const lock = "lock.json"

var manifests = []string{"**/*.yaml"}

var pinsFiles = declaration.Files{
	Inputs:   slices.Concat(manifests, names.Inputs, declaration.ModuleConfig),
	Network: true,
	Outputs: []declaration.Output{
		{Kind: declaration.Shared, Paths: manifests, Part: declaration.Field("image")},
		{Kind: declaration.Exclusive, InModule: true, Paths: []string{lock}},
		{
			Kind:  declaration.Shared,
			Paths: []string{"modules/*/README.md"},
			Part:  declaration.Regions("a", "b"),
		},
		{Kind: declaration.Shared, Paths: []string{lock}, Part: declarations.Owned("c", "d")},
	},
}

var emptyDirectoriesFiles = declaration.Files{Inputs: declaration.AllFiles}

var badFiles = declaration.Files{Inputs: strings.Fields("a b")}

var bracedFiles = declaration.Files{Inputs: []string{"{.a,.b}.toml", "c/**"}}

var unregisteredFiles = declaration.Files{
	Outputs: []declaration.Output{{Kind: declaration.Shared, Part: parts.Unregistered()}},
}
`,
	"cmd/x/pkg/names/names.go": `package names

var Inputs = append([]string{"x/**"}, "y/**")
`,
	"cmd/x/pkg/parts/parts.go": `package parts

import "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"

var unregistered = &declaration.PartKind{Name: "Unregistered"}

func Unregistered() declaration.Part {
	return unregistered.Part()
}
`,
}

//nolint:gochecknoinits // a test registers its part as an owner does, from its init
func init() {
	model.RegisterPart(Owned)
}

// owned is the kind of part Owned returns.
var owned = &model.PartKind{Name: "Owned", Owns: "owned"}

// Owned is a part of a kind this package registers, as a package that owns a
// kind of part does, for a declaration of another package to call.
func Owned(names ...string) model.Part {
	return owned.Part(names...)
}

// declaringRead reads a file of declaring, or of the library's source.
func declaringRead(file string) (string, error) {
	if contents, ok := declaring[file]; ok {
		return contents, nil
	}

	if rel, ok := strings.CutPrefix(file, path.Dir(libraryDir)+"/"); ok {
		b, err := fs.ReadFile(os.DirFS(pkgDir), rel)

		return string(b), err
	}

	return "", fs.ErrNotExist
}

// declaringList lists the Go files of dir in declaring, or of a package of
// the library's module.
func declaringList(dir string) ([]string, error) {
	if rel, ok := strings.CutPrefix(dir, path.Dir(libraryDir)+"/"); ok {
		entries, err := os.ReadDir(path.Join(pkgDir, rel))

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
// its package and of others, joined, and its outputs in its module placed. The
// check of a collection's items reads its collection's Files.
func TestDeclared(t *testing.T) {
	got, err := declared(declaringRead, declaringList, declaringMods, map[string]string{
		xPins:                   xDir,
		"x/empty-directories":   xDir,
		"x/empty-directories/a": xDir,
		"x/undeclared":          xDir,
	})
	if err != nil {
		t.Fatal(err)
	}

	want := ownership.Declarations{
		xPins: {
			Inputs:  []string{"**/*.yaml", "x/**", "y/**", model.Config, "**/dagger-module.toml"},
			Network: true,
			Outputs: []model.Output{{
				Kind: model.Shared, Paths: []string{"**/*.yaml"}, Part: model.Field("image"),
			}, {
				Kind: model.Exclusive, Paths: []string{"cmd/x/lock.json"},
			}, {
				Kind: model.Shared, Paths: []string{"modules/*/README.md"},
				Part: model.Regions("a", "b"),
			}, {
				Kind: model.Shared, Paths: []string{"lock.json"}, Part: Owned("c", "d"),
			}},
		},
		"x/empty-directories":   {Inputs: model.AllFiles},
		"x/empty-directories/a": {Inputs: model.AllFiles},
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

	_, err = declared(declaringRead, declaringList, declaringMods, map[string]string{
		"x/unregistered": xDir,
	})
	if err == nil || !strings.Contains(err.Error(), "example.com/x/pkg/parts.Unregistered, "+
		"a Part constructor no package this process imports registers") {
		t.Errorf("declared = %v, want the Part constructor no package registers", err)
	}

	_, err = declared(declaringRead, declaringList, declaringMods, map[string]string{
		"x/braced": xDir,
	})
	if err == nil || !strings.Contains(err.Error(), "x/braced reads {.a,.b}.toml, "+
		"but Dagger's include patterns do not expand braces") {
		t.Errorf("declared = %v, want the braced pattern refused", err)
	}

	_, err = declared(declaringRead, func(string) ([]string, error) {
		return nil, fs.ErrNotExist
	}, declaringMods, map[string]string{xPins: xDir})
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("declared = %v, want the listing's error", err)
	}
}

// Every output kind and Part constructor of the declaration package is one a
// declaration may use: the output kinds by name, and each Part constructor
// registered.
func TestDeclarationParts(t *testing.T) {
	fset := token.NewFileSet()

	entries, err := os.ReadDir(path.Join(pkgDir, "declaration"))
	if err != nil {
		t.Fatal(err)
	}

	declarationPkg := &pkg{self: true}

	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}

		file, err := parser.ParseFile(fset, path.Join(pkgDir, "declaration", e.Name()), nil,
			parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}

		for _, d := range file.Decls {
			switch d := d.(type) {
			case *ast.FuncDecl:
				key := model.PartKey{ImportPath: self, Name: d.Name.Name}
				if _, ok := model.RegisteredPart(key); returnsPart(declarationPkg, file, d) && !ok {
					t.Errorf("%s declares %s, which the declaration package does not register",
						e.Name(), d.Name.Name)
				}
			case *ast.GenDecl:
				for _, name := range declaredOutputKinds(d) {
					if _, ok := outputKinds[name]; !ok {
						t.Errorf("%s declares %s, which outputKinds leaves out", e.Name(), name)
					}
				}
			}
		}
	}
}

// declaredOutputKinds returns the constants d declares of type OutputKind:
// those of a spec that names the type, and those of the specs with no type
// that follow it, which repeat it.
func declaredOutputKinds(d *ast.GenDecl) []string {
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

// self is the declaration package's import path, which a module declares its
// files through.
func TestSelf(t *testing.T) {
	if want := reflect.TypeFor[declaration.Files]().PkgPath(); self != want {
		t.Errorf("self = %q, want %q", self, want)
	}
}

// filesVar names a function's Files from Dagger's name for it, and a
// collection item's check by its collection's.
func TestFilesVar(t *testing.T) {
	for fn, want := range map[string]string{
		"pins":              "pinsFiles",
		"empty-directories": "emptyDirectoriesFiles",
		"a-b-c":             "aBCFiles",
		"modules/lint":      "modulesFiles",
		"documents/a-b":     "documentsFiles",
	} {
		if got := filesVar(fn); got != want {
			t.Errorf("filesVar(%q) = %q, want %q", fn, got, want)
		}
	}
}
