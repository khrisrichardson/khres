// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package requirements_test

import (
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/requirements"
)

// TestRequiredBy checks that the modules that require one at a version are named, and not
// the main module or one that requires it at another.
func TestRequiredBy(t *testing.T) {
	const graph = `example.com/main example.com/sys@v0.2.0
example.com/main example.com/crypto@v0.9.0
example.com/net@v0.8.0 example.com/sys@v0.2.0
example.com/crypto@v0.9.0 example.com/sys@v0.2.0
example.com/crypto@v0.8.0 example.com/sys@v0.1.0
example.com/crypto@v0.9.0 example.com/system@v0.2.0
`

	want := []string{"example.com/crypto@v0.9.0", "example.com/net@v0.8.0"}
	if got := requirements.RequiredBy(graph, "example.com/sys", "v0.2.0"); !slices.Equal(got, want) {
		t.Errorf("RequiredBy = %q; want %q", got, want)
	}

	if got := requirements.RequiredBy(graph, "example.com/sys", "v0.3.0"); len(got) != 0 {
		t.Errorf("RequiredBy = %q; want none", got)
	}
}
