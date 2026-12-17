// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package module

import (
	"reflect"
	"testing"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/workspace"
)

// A type of this package, to read its import path by.
type local struct{}

// Each part is registered by this package's import path and its name.
func TestPartsRegistered(t *testing.T) {
	if err := workspace.RefusedParts(); err != nil {
		t.Fatal(err)
	}

	importPath := reflect.TypeFor[local]().PkgPath()
	for _, name := range []string{"GoRequires", "GoReplaces"} {
		if _, ok := workspace.RegisteredPart(workspace.PartKey{
			ImportPath: importPath, Name: name,
		}); !ok {
			t.Errorf("%s.%s is not registered", importPath, name)
		}
	}
}
