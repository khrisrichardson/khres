// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"

	"dagger/transform/docs"
)

// TestRegions checks that Docs claims the regions of the tables it writes.
func TestRegions(t *testing.T) {
	want := declaration.Regions(docs.Names()...)
	if got := docsFiles.Outputs[0].Part; got.String() != want.String() {
		t.Errorf("Docs claims %s, want %s", got, want)
	}
}
