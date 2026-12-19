// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package declaration

import (
	"reflect"
	"testing"
)

// Each Part constructor of this package is registered by its own import path,
// which a declaration calls it by, and makes the part the model's constructor
// makes.
func TestParts(t *testing.T) {
	if err := RefusedParts(); err != nil {
		t.Fatal(err)
	}

	self := reflect.TypeFor[Files]().PkgPath()
	for name, want := range map[string]Part{
		"Regions": Regions(), "Field": Field(), "Layout": Layout(),
		"TOMLKeys": TOMLKeys(), "Cleanup": Cleanup(), "Seed": Seed(),
	} {
		fn, ok := RegisteredPart(PartKey{ImportPath: self, Name: name})
		if !ok {
			t.Errorf("%s is not registered by %s", name, self)

			continue
		}

		part, _ := reflect.TypeAssert[Part](fn.Call(nil)[0])
		if part.String() != want.String() || part.Owns() != want.Owns() {
			t.Errorf("%s registers a constructor of %s", name, part)
		}
	}
}
