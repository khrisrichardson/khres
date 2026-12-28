// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package declaration_test

import (
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
)

func TestModuleHome(t *testing.T) {
	for source, want := range map[string]string{
		"modules/o/r/cmd/transform/.dagger": "modules/o/r/cmd/transform",
		"modules/o/r/cmd/r":                 "modules/o/r/cmd/r",
	} {
		if got := declaration.DaggerModuleHome(source); got != want {
			t.Errorf("DaggerModuleHome(%q) = %q, want %q", source, got, want)
		}
	}
}
