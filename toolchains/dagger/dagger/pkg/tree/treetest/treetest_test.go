// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package treetest_test

import (
	"maps"
	"testing"

	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/tree"
	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/tree/treetest"
)

// The trees held in memory meet the contract every implementation meets. The
// contract runs here, not in tree's tests, so that a module importing tree
// needs nothing of treetest.
func TestFiles(t *testing.T) {
	t.Parallel()

	treetest.Run(t, func(_ *testing.T, from, to map[string]string) tree.Changes {
		return tree.Diff{From: maps.Clone(from), To: maps.Clone(to)}
	})
}
