// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-git/go-git/v5"
)

// The go.mod of a module that imports another of its repository, and does not
// require it yet.
const importer = "module example.com/app\n\ngo 1.26.0\n"

// repository returns a checkout of two modules, app, which imports lib.
func repository(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()
	if _, err := git.PlainInit(dir, false); err != nil {
		t.Fatal(err)
	}

	for name, contents := range map[string]string{
		"app/go.mod":  importer,
		"app/main.go": "package main\n\nimport _ \"example.com/lib/words\"\n\nfunc main() {}\n",
		"lib/go.mod":  "module example.com/lib\n\ngo 1.26.0\n", "lib/words/words.go": "package words\n",
	} {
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

// A module gets the replace of one it imports before it requires it, and a
// second run changes nothing.
func TestRun(t *testing.T) {
	dir := repository(t)

	for i, want := range []string{"app/go.mod\n", ""} {
		var out strings.Builder
		if err := run(t.Context(), []string{dir}, &out); err != nil {
			t.Fatal(err)
		}

		if out.String() != want {
			t.Errorf("run %d changed %q, want %q", i+1, out.String(), want)
		}
	}

	got, err := fs.ReadFile(os.DirFS(dir), "app/go.mod")
	if err != nil {
		t.Fatal(err)
	}

	if want := "\nreplace example.com/lib => ../lib\n"; !strings.HasPrefix(string(got), importer) ||
		!strings.HasSuffix(string(got), want) {
		t.Errorf("app/go.mod = %q, want %q and then %q", got, importer, want)
	}
}

// What is no checkout, and more than one directory, are refused.
func TestRunRefused(t *testing.T) {
	for _, args := range [][]string{{t.TempDir()}, {".", "."}} {
		if err := run(t.Context(), args, &strings.Builder{}); err == nil {
			t.Errorf("run(%q): want an error", args)
		}
	}
}
