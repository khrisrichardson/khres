// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package treetest_test

import (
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
