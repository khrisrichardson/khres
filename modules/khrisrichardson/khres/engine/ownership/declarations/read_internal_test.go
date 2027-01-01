// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package declarations

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"path"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership"
)

// libraryDir is the declaration package's directory in the workspace.
const libraryDir = "modules/khrisrichardson/khres/engine/declaration"

// xMod is the go.mod of the module that holds xDir.
const xMod = "cmd/x/go.mod"

// pkgDir is the directory of the library's Go module, from this package's.
const pkgDir = "../.."

// declaring is a module whose generators declare their Files every way
// Declared reads, and one way it does not.
var declaring = map[string]string{
	xMod: "module example.com/x\n",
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

var declaringMods = []string{xMod, path.Join(path.Dir(libraryDir), "go.mod")}

// declared reads each generator's Files from source: constants, variables of
// its package and of others, joined. The check of a collection's items reads its
// collection's Files.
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
			Inputs: []string{
				"**/*.yaml", "x/**", "y/**", model.Config, "**/dagger-module.toml",
				"**/" + model.DataFile,
			},
			Network: true,
			Outputs: []model.Output{{
				Kind: model.Shared, Paths: []string{"**/*.yaml"}, Part: model.Field("image"),
			}, {
				Kind: model.Exclusive, Paths: []string{"lock.json"}, InModule: true,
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

// zFile is a file whose name says nothing of a build.
const zFile = "z.go"

// buildFiles is a module whose generator declares its Files in main.go, with inputs of
// another file, or in that file itself.
func buildFiles(declares, file, other string) map[string]string {
	return map[string]string{
		xMod:                       "module example.com/x\n",
		path.Join(xDir, "main.go"): "package main\n\nimport \"" + self + "\"\n\n" + declares,
		path.Join(xDir, file):      other,
	}
}

// declaredIn is declared of the generator pins over files alone.
func declaredIn(files map[string]string) (ownership.Declarations, error) {
	read := func(file string) (string, error) {
		contents, ok := files[file]
		if !ok {
			return "", fs.ErrNotExist
		}

		return contents, nil
	}
	list := func(dir string) ([]string, error) {
		var names []string

		for _, file := range slices.Sorted(maps.Keys(files)) {
			if path.Dir(file) == dir && path.Ext(file) == ".go" {
				names = append(names, path.Base(file))
			}
		}

		return names, nil
	}

	return declared(read, list, []string{xMod}, map[string]string{xPins: xDir})
}

// declared reads only the files the engine's build includes: a variable of the same
// name in a file it leaves out, whatever its name sorts after, changes nothing, and
// that file need not parse.
func TestDeclaredBuild(t *testing.T) {
	const (
		declares = "var inputs = []string{\"a\"}\n\n" +
			"var pinsFiles = declaration.Files{Inputs: inputs}\n"
		uses  = "var pinsFiles = declaration.Files{Inputs: inputs}\n"
		other = "package main\n\nvar inputs = []string{\"b\"}\n"
	)

	for name, tc := range map[string]struct {
		declares, file, other string
		want                  string
	}{
		"a file no build includes":   {declares, zFile, "//go:build ignore\n\n" + other, "a"},
		"a file for another system":  {declares, "z_windows.go", other, "a"},
		"a file for cgo":             {declares, zFile, "//go:build cgo\n\n" + other, "a"},
		"a file behind a tag":        {declares, zFile, "//go:build mine\n\n" + other, "a"},
		"a file the command ignores": {declares, "_z.go", other, "a"},
		"a file left out that doesn't parse": {
			declares, zFile, "//go:build ignore\n\npackage main\n\nvar =\n", "a",
		},
		"a file for Linux":       {uses, "z_linux.go", other, "b"},
		"a file for this system": {uses, "z_" + runtime.GOARCH + ".go", other, "b"},
	} {
		got, err := declaredIn(buildFiles(tc.declares, tc.file, tc.other))

		want := ownership.Declarations{xPins: {Inputs: []string{tc.want}}}
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: declared = %#v, %v, want %#v", name, got, err, want)
		}
	}
}

// declared refuses a declaration that rests on a file the engine's build leaves out,
// naming the file, rather than find nothing declared.
func TestDeclaredLeftOut(t *testing.T) {
	const declares = "var pinsFiles = declaration.Files{Inputs: inputs}\n"

	for name, tc := range map[string]struct {
		files map[string]string
		want  string
	}{
		"the declaration": {
			buildFiles("", "z_windows.go", "package main\n\nimport \""+self+"\"\n\n"+
				"var pinsFiles = declaration.Files{}\n"),
			"x/pins: cmd/x/z_windows.go declares pinsFiles, but the engine's build",
		},
		"what it uses": {
			buildFiles(declares, "z_windows.go", "package main\n\nvar inputs []string\n"),
			"cmd/x/z_windows.go declares inputs, but the engine's build",
		},
		"a constraint that doesn't parse": {
			buildFiles(declares, zFile, "//go:build (\n\npackage main\n"),
			"read the build constraint of cmd/x/z.go",
		},
	} {
		got, err := declaredIn(tc.files)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: declared = %v, %v, want the error %q", name, got, err, tc.want)
		}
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

// declared returns what an evaluator of the workspace whose files read and list read, and
// whose go.mod files are mods, declares of functions.
func declared(
	read func(string) (string, error), list func(string) ([]string, error),
	mods []string, functions map[string]string,
) (ownership.Declarations, error) {
	e, err := newEvaluator(read, list, mods)
	if err != nil {
		return nil, err
	}

	return e.declared(functions)
}

// ownFiles finds a function's Files from Dagger's name for it, which drops the case of an
// initialism, and a collection item's check by its collection's.
func TestOwnFiles(t *testing.T) {
	for fn, want := range map[string]string{
		"pins":              "pinsFiles",
		"empty-directories": "emptyDirectoriesFiles",
		"a-b-c":             "aBCFiles",
		"modules/lint":      "modulesFiles",
		"documents/a-b":     "documentsFiles",
		"exported-api":      "exportedAPIFiles",
		"sbomscan":          "sbomScanFiles",
		"modules-v-2":       "modulesV2Files",
	} {
		p := &pkg{vars: map[string]spec{want: {}, "otherFiles": {}, fn: {}}}
		if got, err := p.ownFiles(fn); got != want || err != nil {
			t.Errorf("ownFiles(%q) = %q, %v, want %q", fn, got, err, want)
		}
	}

	p := &pkg{dir: "cmd/x", vars: map[string]spec{"sbomFiles": {}, "sBOMFiles": {}}}
	if got, err := p.ownFiles("sbom"); err == nil ||
		!strings.Contains(err.Error(), "cmd/x declares its Files more than once: sBOMFiles, sbomFiles") {
		t.Errorf("ownFiles = %q, %v, want both names refused", got, err)
	}

	if got, err := p.ownFiles("bom"); got != "" || err != nil {
		t.Errorf("ownFiles(bom) = %q, %v, want none", got, err)
	}
}
