// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package krmignore_test

import (
	"testing"

	"github.com/khrisrichardson/khres/modules/kptdev/krm-functions-catalog/pkg/krmignore"
)

// A pattern reads as gitignore reads it: a directory pattern skips what the
// directory holds, at any depth unless anchored, and ! takes a path back.
func TestIgnored(t *testing.T) {
	m := krmignore.New(`# Examples keep stale pins.
examples/
testdata/
/top.yaml
*.secret.yaml
!keep.secret.yaml
`)
	for file, want := range map[string]bool{
		"examples/app.yaml":   true,
		"a/b/examples/a.yaml": true,
		"a/testdata/b/c.yaml": true,
		"top.yaml":            true,
		"sub/top.yaml":        false,
		"a/b.secret.yaml":     true,
		"keep.secret.yaml":    false,
		"examples.yaml":       false,
		"env.yaml":            false,
	} {
		if got := m.Ignored(file); got != want {
			t.Errorf("Ignored(%q) = %v, want %v", file, got, want)
		}
	}
}
