// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package declaration

import (
	"reflect"
	"strings"
	"testing"
)

// self is the declaration package's import path.
var self = reflect.TypeFor[Part]().PkgPath()

// Each Part constructor this package holds is registered by its package's
// import path and its name, and none is refused.
func TestEngineParts(t *testing.T) {
	if err := RefusedParts(); err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"Regions", "Layout", "Seed"} {
		fn, ok := RegisteredPart(PartKey{ImportPath: self, Name: name})
		if !ok {
			t.Errorf("%s is not registered", name)

			continue
		}

		part, _ := reflect.TypeAssert[Part](fn.Call(nil)[0])
		if got := part.String(); got != name+"()" {
			t.Errorf("%s registers a constructor of %s", name, got)
		}
	}
}

// holder holds a method, which a declaration calls by no package's name.
type holder struct{}

// Part returns a Part.
func (holder) Part() Part { return Layout() }

// NoPart returns no Part.
func NoPart() string { return "" }

// TakesInt takes an int.
func TakesInt(int) Part { return Layout() }

// TakesString takes one string, not a variadic list of them.
func TakesString(string) Part { return Layout() }

// RegisterPart refuses what is no exported function of a package that takes
// strings and returns a Part, and a constructor registered twice; RefusedParts
// reports each it refused.
func TestRegisterPartRefuses(t *testing.T) {
	for _, tc := range []struct {
		name        string
		constructor any
		want        string
	}{
		{"not a function", Layout(), "is a function, not"},
		{"a nil function", (func() Part)(nil), "is a function, not"},
		{"a closure", func() Part { return Regions("a") }, "no exported function of a package"},
		{"a method", holder{}.Part, "no exported function of a package"},
		{"no Part", NoPart, "returns no Part alone"},
		{"not strings", TakesInt, "not only strings"},
		{"twice", Regions, "registered twice"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			refused := refusedParts

			t.Cleanup(func() { refusedParts = refused })

			RegisterPart(tc.constructor)

			if err := RefusedParts(); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("RefusedParts = %v, want %q", err, tc.want)
			}
		})
	}
}

// RegisterPart registers a constructor by its package's import path and its
// name, variadic or not.
func TestRegisterPart(t *testing.T) {
	r := map[PartKey]reflect.Value{}
	for _, c := range []any{TakesString, TOMLKeys} {
		if err := addPart(r, c); err != nil {
			t.Fatal(err)
		}
	}

	for _, name := range []string{"TakesString", "TOMLKeys"} {
		if _, ok := r[PartKey{ImportPath: self, Name: name}]; !ok {
			t.Errorf("%s is not registered by %s.%s", name, self, name)
		}
	}
}
