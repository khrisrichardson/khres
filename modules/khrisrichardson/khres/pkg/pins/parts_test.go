// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package pins

import (
	"cmp"
	"reflect"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
)

// Each part is registered by this package's import path and its name.
func TestPartsRegistered(t *testing.T) {
	if err := declaration.RefusedParts(); err != nil {
		t.Fatal(err)
	}

	importPath := reflect.TypeFor[Pin]().PkgPath()
	for _, name := range []string{"SourceSetters", "FileSetters", "PinLines"} {
		if _, ok := declaration.RegisteredPart(declaration.PartKey{
			ImportPath: importPath, Name: name,
		}); !ok {
			t.Errorf("%s.%s is not registered", importPath, name)
		}
	}
}

// orderedSetter is a setter TestSourceSettersOrder registers an order for,
// and unorderedSetter one it does not.
const (
	orderedSetter   = "https://example.com/ordered"
	unorderedSetter = "https://example.com/unordered"
)

// SourceSetters orders a setter's values by the order registered for it, and
// refuses a setter none is registered for.
func TestSourceSettersOrder(t *testing.T) {
	owns := func(setter string) bool { return setter == orderedSetter }
	RegisterOrder(owns, func(a, b string) (int, error) { return cmp.Compare(len(a), len(b)), nil })

	if got, err := SourceSetters().Order(orderedSetter, "9", "10"); err != nil || got != -1 {
		t.Errorf("Order(9, 10) = %d, %v, want -1 by the registered order", got, err)
	}

	if _, err := SourceSetters().Order(unorderedSetter, "9", "10"); err == nil {
		t.Error("Order of a setter with no registered order succeeded")
	}
}
