// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package module

import (
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/mod/modfile"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// goTree is a tree of Go modules laid out where Go and a glob might part ways:
// a module nested in another, one in a vendor directory, which Go skips, and
// those in testdata, _, . and node_modules directories, which it keeps.
var goTree = map[string]string{
	goMod:                       "module example.com/root\n\ngo 1.21\n",
	"root.go":                   "package root\n",
	"library/library.go":        "package library\n",
	"library/testdata/bad.go":   "package bad\n",
	"nested/go.mod":             "module example.com/nested\n\ngo 1.21\n",
	"nested/nested.go":          "package nested\n",
	"nested/cmd/tool/main.go":   "package main\n\nfunc main() {}\n",
	"vendor/x/go.mod":           "module example.com/x\n\ngo 1.21\n",
	"vendor/x/x.go":             "package x\n",
	"_underscore/go.mod":        "module example.com/underscore\n\ngo 1.21\n",
	".hidden/go.mod":            "module example.com/hidden\n\ngo 1.21\n",
	"node_modules/p/go.mod":     "module example.com/p\n\ngo 1.21\n",
	"library/testdata/m/go.mod": "module example.com/m\n\ngo 1.21\n",
}

// writeGoTree writes goTree into a new directory and returns it. It skips
// the test without a go binary, since each test of the tree takes go as its
// oracle.
func writeGoTree(t *testing.T) string {
	t.Helper()

	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go binary not found; go is the oracle these tests compare against")
	}

	dir := t.TempDir()
	for name, contents := range goTree {
		file := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(file, []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	return dir
}

// runGo runs command, a go command, in dir, offline and with this machine's
// Go, in workspace mode, and returns what it prints.
func runGo(t *testing.T, dir string, command *exec.Cmd) string {
	t.Helper()

	command.Dir = dir

	command.Env = append(os.Environ(),
		"GOWORK=", "GOFLAGS=", "GOTOOLCHAIN=local", "GOPROXY=off")

	out, err := command.Output()
	if err != nil {
		t.Fatalf("%s: %v", command, err)
	}

	return string(out)
}

// goWorkModules returns the directories of the modules go work use -r finds
// in dir, Go's own discovery of a tree's modules, which it writes to go.work.
func goWorkModules(t *testing.T, dir string) []string {
	t.Helper()

	runGo(t, dir, exec.CommandContext(t.Context(), "go", "work", "init"))
	runGo(t, dir, exec.CommandContext(t.Context(), "go", "work", "use", "-r", "."))

	contents, err := fs.ReadFile(os.DirFS(dir), "go.work")
	if err != nil {
		t.Fatal(err)
	}

	work, err := modfile.ParseWork("go.work", contents, nil)
	if err != nil {
		t.Fatal(err)
	}

	dirs := make([]string, 0, len(work.Use))
	for _, u := range work.Use {
		dirs = append(dirs, path.Clean(u.Path))
	}

	slices.Sort(dirs)

	return dirs
}

// GoModulesIn and GoLayoutOf find exactly the modules Go finds, by a glob the
// engine runs with no Go toolchain: go work use -r is the oracle, so the two
// ways of finding modules cannot drift apart.
func TestGoModulesAsGoFindsThem(t *testing.T) {
	dir := writeGoTree(t)
	source := tree.FS{FS: os.DirFS(dir)}

	mods, err := GoModulesIn(t.Context(), source)
	if err != nil {
		t.Fatal(err)
	}

	found := make([]string, 0, len(mods))
	for _, m := range mods {
		found = append(found, m.Path)
	}

	// GoModulesIn sorts by go.mod file, which puts the root's after a
	// directory such as .hidden; the set is what Go must agree with.
	slices.Sort(found)

	layout, err := GoLayoutOf(t.Context(), source)
	if err != nil {
		t.Fatal(err)
	}

	want := goWorkModules(t, dir)
	if !slices.Equal(found, want) {
		t.Errorf("GoModulesIn = %q, go work use -r = %q", found, want)
	}

	if !slices.Equal(layout.Modules, want) {
		t.Errorf("GoLayoutOf modules = %q, go work use -r = %q", layout.Modules, want)
	}

	// The control: the tree holds a module Go skips, so a glob that kept it
	// would disagree.
	if slices.Contains(want, "vendor/x") {
		t.Error("go work use -r kept the vendor directory's module; the tree no longer tells")
	}
}

// GoLayoutOf finds every Go package that go list finds, main packages among
// them, so what is read for a module's packages misses none: go list ./...
// over every module is the oracle. A glob may find more, such as testdata,
// which Go leaves out, and reading more is safe.
func TestGoPackagesAsGoFindsThem(t *testing.T) {
	dir := writeGoTree(t)
	goWorkModules(t, dir)

	layout, err := GoLayoutOf(t.Context(), tree.FS{FS: os.DirFS(dir)})
	if err != nil {
		t.Fatal(err)
	}

	listed := strings.Fields(runGo(t, dir,
		exec.CommandContext(t.Context(), "go", "list", "-e", "-f", "{{.Dir}}", "./...")))
	if len(listed) == 0 {
		t.Fatal("go list found no package; the tree no longer tells")
	}

	for _, d := range listed {
		rel, err := filepath.Rel(dir, d)
		if err != nil {
			t.Fatal(err)
		}

		if p := filepath.ToSlash(rel); !slices.Contains(layout.Packages, p) {
			t.Errorf("go list finds package %s, GoLayoutOf does not: %q", p, layout.Packages)
		}
	}
}
