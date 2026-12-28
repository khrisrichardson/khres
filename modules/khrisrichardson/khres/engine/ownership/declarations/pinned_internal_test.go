// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package declarations

import (
	"context"
	"io/fs"
	"maps"
	"os"
	"path"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// consumer is a workspace that pins remote, config's module from elsewhere,
// and holds none of its source.
var consumer = tree.Files{
	model.Config:                   config,
	".github/workflows/ci.yaml":    "on: push\n",
	"unrelated/notes/README.md":    "# Notes\n",
	".github/actions/a/action.yml": "runs: {}\n",
}

// remoteDir is remote's directory in its own repository, and remoteWorkflows
// the check of remote that reads the consumer's workflows.
const (
	remoteDir       = "cmd/r"
	remoteWorkflows = "remote/workflows"
)

// remoteFiles is the source of remote's repository at remoteRef: a check that
// reads the consumer's workflows, a generator that reads them, and one that
// writes, each declared as a local module declares it.
var remoteFiles = map[string]string{
	"cmd/r/go.mod": "module example.com/r\n",
	"cmd/r/main.go": `package main

import "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"

var workflowsFiles = declaration.Files{
	Inputs: []string{".github/actions/**", ".github/workflows/*.yaml"},
}

var genFiles = declaration.Files{Inputs: []string{".github/workflows/*.yaml"}}

var writeFiles = declaration.Files{
	Outputs: []declaration.Output{{Kind: declaration.Exclusive, Paths: []string{"out.txt"}}},
}
`,
}

// remoteTree is remoteFiles with the declaration package's source, which its
// declarations import, at the declaration package's place in the repository.
func remoteTree(t *testing.T) tree.Files {
	t.Helper()

	files := tree.Files{}
	maps.Copy(files, remoteFiles)

	root := os.DirFS(pkgDir)

	files[path.Join(path.Dir(libraryDir), "go.mod")] = readFile(t, root, "go.mod")

	err := fs.WalkDir(root, "declaration", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(name, ".go") ||
			strings.HasSuffix(name, "_test.go") {
			return err
		}

		files[path.Join(path.Dir(libraryDir), name)] = readFile(t, root, name)

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	return files
}

// readFile returns name of root.
func readFile(t *testing.T, root fs.FS, name string) string {
	t.Helper()

	b, err := fs.ReadFile(root, name)
	if err != nil {
		t.Fatal(err)
	}

	return string(b)
}

// fetchRemote returns a Fetch that returns remoteTree for remoteRef, counting
// each fetch in fetches, and fails for any other ref.
func fetchRemote(t *testing.T, fetches *[]string) Fetch {
	t.Helper()

	source := remoteTree(t)

	return func(_ context.Context, ref string) (tree.Tree, string, error) {
		*fetches = append(*fetches, ref)
		if ref != remoteRef {
			return nil, "", fs.ErrNotExist
		}

		return source, remoteDir, nil
	}
}

// A check of a module from elsewhere declares what it reads in the module's
// own source, as fetched: its patterns name the consumer's files, as a local
// module's do, and the module is fetched once.
func TestChecksPinned(t *testing.T) {
	var fetches []string

	got, err := Checks(t.Context(), consumer, fetchRemote(t, &fetches),
		[]string{remoteWorkflows, "remote/undeclared"}, nil)
	if err != nil {
		t.Fatal(err)
	}

	want := ownership.Declarations{
		remoteWorkflows:     {Inputs: []string{".github/actions/**", ".github/workflows/*.yaml"}},
		"remote/undeclared": {},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Checks = %v, want %v", got, want)
	}

	if !slices.Equal(fetches, []string{remoteRef}) {
		t.Errorf("fetched %v, want %s once", fetches, remoteRef)
	}

	matched, err := consumer.Matching(t.Context(), got[remoteWorkflows].Inputs)
	if err != nil {
		t.Fatal(err)
	}

	reads := []string{".github/actions/a/action.yml", ".github/workflows/ci.yaml"}
	if !slices.Equal(matched, reads) {
		t.Errorf("remote/workflows reads %v of the consumer, want %v", matched, reads)
	}
}

// A check of a module dagger.toml does not record declares nothing, so Checks
// refuses it, as a failed fetch of a pinned module's source fails it.
func TestChecksPinnedRefuses(t *testing.T) {
	var fetches []string

	_, err := Checks(t.Context(), consumer, fetchRemote(t, &fetches), []string{"unknown/c"}, nil)
	if err == nil || !strings.Contains(err.Error(), "unknown/c") {
		t.Errorf("Checks = %v, want unknown/c refused", err)
	}

	failing := func(context.Context, string) (tree.Tree, string, error) {
		return nil, "", fs.ErrNotExist
	}

	_, err = Checks(t.Context(), consumer, failing, []string{remoteWorkflows}, nil)
	if err == nil || !strings.Contains(err.Error(), remoteRef) {
		t.Errorf("Checks = %v, want the fetch of %s failed", err, remoteRef)
	}
}

// A generator of a module from elsewhere declares what it reads in the
// module's own source; one that declares an output is refused, naming it.
func TestGeneratorsPinned(t *testing.T) {
	withBuiltins(t, registered)

	var fetches []string

	got, err := Generators(t.Context(), consumer, fetchRemote(t, &fetches), []string{"remote/gen"})
	if err != nil {
		t.Fatal(err)
	}

	want := ownership.Declarations{"remote/gen": {Inputs: []string{".github/workflows/*.yaml"}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Generators = %v, want %v", got, want)
	}

	_, err = Generators(t.Context(), consumer, fetchRemote(t, &fetches), []string{"remote/write"})
	if err == nil || !strings.Contains(err.Error(), "remote/write") ||
		!strings.Contains(err.Error(), "outputs") {
		t.Errorf("Generators = %v, want remote/write's outputs refused", err)
	}
}

// A function of a module from elsewhere is built from what its pin in
// dagger.toml names, so it is built from dagger.toml.
func TestCodePinned(t *testing.T) {
	withBuiltins(t, registered)

	got, err := Code(t.Context(), consumer, []string{remoteWorkflows})
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{model.Config}; !slices.Equal(got[remoteWorkflows], want) {
		t.Errorf("Code = %v, want %v", got, want)
	}
}
