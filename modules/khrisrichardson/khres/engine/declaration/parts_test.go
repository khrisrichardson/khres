// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package declaration_test

import (
	"reflect"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
)

// Each Part constructor of this package is registered by its own import path,
// which a declaration calls it by, and makes the part the model's constructor
// makes.
func TestParts(t *testing.T) {
	if err := declaration.RefusedParts(); err != nil {
		t.Fatal(err)
	}

	self := reflect.TypeFor[declaration.Files]().PkgPath()
	for name, want := range map[string]declaration.Part{
		"Regions": declaration.Regions(), "Field": declaration.Field(), "Layout": declaration.Layout(),
		"TOMLKeys": declaration.TOMLKeys(), "Cleanup": declaration.Cleanup(), "Seed": declaration.Seed(),
	} {
		fn, ok := declaration.RegisteredPart(declaration.PartKey{ImportPath: self, Name: name})
		if !ok {
			t.Errorf("%s is not registered by %s", name, self)

			continue
		}

		part, _ := reflect.TypeAssert[declaration.Part](fn.Call(nil)[0])
		if part.String() != want.String() || part.Owns() != want.Owns() {
			t.Errorf("%s registers a constructor of %s", name, part)
		}
	}
}
