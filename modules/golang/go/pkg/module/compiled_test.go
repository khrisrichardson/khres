// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package module

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// assembly is a file a package of the tests is built from beside its Go file.
const assembly = "lib/add_amd64.s"

// CompiledSources are every extension go/build knows of a file it builds a package
// from: those of the function that sorts such files, in the source of the go command
// that runs the tests.
func TestCompiledSourcesAreGos(t *testing.T) {
	root, err := exec.CommandContext(t.Context(), "go", "env", "GOROOT").Output()
	if err != nil {
		t.Fatal(err)
	}

	file := filepath.Join(strings.TrimSpace(string(root)), "src", "go", "build", "build.go")

	parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}

	var want []string

	for _, decl := range parsed.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "fileListForExt" {
			continue
		}

		ast.Inspect(fn, func(n ast.Node) bool {
			if lit, ok := n.(*ast.BasicLit); ok {
				want = append(want, "**/*"+strings.Trim(lit.Value, `"`))
			}

			return true
		})
	}

	if got := slices.Sorted(slices.Values(CompiledSources)); !slices.Equal(got, sorted(want)) {
		t.Errorf("CompiledSources = %q, want those of go/build, %q", got, want)
	}
}

// CompiledFiles finds each file go list says a package is built from beside its Go
// files, of every kind it reports: go list is the oracle.
func TestCompiledFilesAsGoFindsThem(t *testing.T) {
	dir := t.TempDir()

	source := tree.Files{
		goMod: "module example.com/a\n", "a.go": "package a\n",
		"notes.md": "", "data.json": "", "script.sh": "",
	}
	for _, pattern := range CompiledSources {
		source["a"+path.Ext(pattern)] = ""
	}

	for name, contents := range source {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	command := exec.CommandContext(t.Context(), "go", "list", "-e", "-json=CFiles,CXXFiles,MFiles,"+
		"HFiles,FFiles,SFiles,SwigFiles,SwigCXXFiles,SysoFiles,IgnoredOtherFiles", ".")
	command.Dir = dir

	command.Env = append(os.Environ(),
		"GOWORK=off", "GOFLAGS=", "GOTOOLCHAIN=local", "GOPROXY=off")

	out, err := command.Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}

	var kinds map[string][]string
	if err = json.Unmarshal(out, &kinds); err != nil {
		t.Fatal(err)
	}

	var listed []string
	for _, files := range kinds {
		listed = append(listed, files...)
	}

	slices.Sort(listed)

	got, err := CompiledFiles(t.Context(), source)
	if err != nil {
		t.Fatal(err)
	}

	if len(got) != len(CompiledSources) || !slices.Equal(got, listed) {
		t.Errorf("CompiledFiles = %q, want what go list reports, %q", got, listed)
	}
}

// A file is one a package is built from only beside a Go file, and what loads the
// packages reads it, whatever platform it is for. A Discovery is given only what it
// says it reads, as the engine gives it.
func TestCompiled(t *testing.T) {
	source := tree.Files{
		"lib/go.mod":   "module lib\n",
		"lib/add.go":   libPackage,
		assembly:       "",
		"lib/doc/x.c":  "",
		"firmware/a.c": "",
	}

	only := func(reads model.Files) tree.Tree {
		files, err := source.Matching(t.Context(), reads.Inputs)
		if err != nil {
			t.Fatal(err)
		}

		held := tree.Files{}
		for _, f := range files {
			held[f] = source[f]
		}

		return held
	}

	for name, inputs := range map[string][]string{
		"PackageFiles": PackageFiles, Packages: {Packages},
	} {
		files, _, err := discovery.Resolve(t.Context(), model.Files{Inputs: inputs}, only)
		if err != nil {
			t.Fatal(err)
		}

		got, err := source.Matching(t.Context(), files.Inputs)
		if err != nil {
			t.Fatal(err)
		}

		if want := []string{"lib/add.go", assembly, "lib/go.mod"}; !slices.Equal(got, want) {
			t.Errorf("%s read %q, want %q", name, got, want)
		}
	}

	items, err := PackagesIn(t.Context(), source)
	if err != nil {
		t.Fatal(err)
	}

	if !slices.Contains(items["lib"], assembly) ||
		strings.Contains(strings.Join(items["lib"], " "), ".c") {
		t.Errorf("the packages of lib read %q, want %s and no C file", items["lib"], assembly)
	}
}
