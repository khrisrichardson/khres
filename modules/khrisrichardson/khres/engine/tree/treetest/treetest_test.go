// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package treetest_test

import (
	"context"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/treetest"
)

// The contract runs here, not in tree's tests, so that a module importing
// tree needs nothing of treetest.

// Trees held in memory meet the contract.
func TestFiles(t *testing.T) {
	t.Parallel()

	treetest.Run(t, func(_ *testing.T, from, to map[string]string) tree.Changes {
		return tree.Diff{From: tree.Files(maps.Clone(from)), To: tree.Files(maps.Clone(to))}
	})
}

// Trees on the host, read through os.DirFS, meet the contract.
func TestDirFS(t *testing.T) {
	t.Parallel()

	treetest.Run(t, func(t *testing.T, from, to map[string]string) tree.Changes {
		t.Helper()

		return tree.Diff{From: os.DirFS(write(t, from)), To: os.DirFS(write(t, to))}
	})
}

// Edits to a tree in memory, and to one on the host, meet the contract, and
// leave the tree they are made to as it was.
func TestEdits(t *testing.T) {
	t.Parallel()

	host := t.TempDir()
	if err := os.CopyFS(host, treetest.EditsFrom()); err != nil {
		t.Fatal(err)
	}

	for kind, from := range map[string]fs.FS{
		"memory": treetest.EditsFrom(), "host": os.DirFS(host),
	} {
		cases := treetest.EditCases()
		for i := range cases {
			c := &cases[i]
			t.Run(kind+"/"+c.Name, func(t *testing.T) {
				t.Parallel()

				change, err := c.Edits.Diff(from)
				runs := func(_ context.Context, name string) (bool, error) {
					info, statErr := fs.Stat(change.To, name)
					if statErr != nil {
						return false, statErr
					}

					return info.Mode()&0o111 != 0, nil
				}

				for _, wrong := range c.Judge(
					t.Context(), treetest.Edited{Changes: change, Runs: runs}, err,
				) {
					t.Error(wrong)
				}

				same := tree.Diff{From: treetest.EditsFrom(), To: from}

				changed, err := same.Changed(t.Context(), nil, nil)
				if err != nil || len(changed) > 0 {
					t.Errorf("the edits changed %q of the tree itself, %v", changed, err)
				}
			})
		}
	}
}

// A case is judged wrong by each thing an implementation can get wrong.
func TestJudge(t *testing.T) {
	t.Parallel()

	from := treetest.EditsFrom()
	never := func(context.Context, string) (bool, error) { return false, nil }
	nothing := treetest.Edited{Changes: tree.Diff{From: from, To: from}, Runs: never}

	for name, c := range map[string]*treetest.EditCase{
		"not refused":    {Refused: true},
		"not changed":    {Changed: []string{"plain.txt"}},
		"other contents": {Edits: tree.Edits{tree.Write("plain.txt", "other")}},
		"may not be run": {Runs: map[string]bool{"script.sh": true}},
		"no directory":   {Kept: []string{"gone"}},
	} {
		if wrong := c.Judge(t.Context(), nothing, nil); len(wrong) != 1 {
			t.Errorf("%s: Judge = %q, want one thing wrong", name, wrong)
		}
	}

	ok := &treetest.EditCase{}
	if wrong := ok.Judge(t.Context(), nothing, fs.ErrInvalid); len(wrong) != 1 {
		t.Errorf("refused: Judge = %q, want one thing wrong", wrong)
	}
}

// write writes files into a new temporary directory and returns it.
func write(t *testing.T, files map[string]string) string {
	t.Helper()

	dir := t.TempDir()

	for name, contents := range files {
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
