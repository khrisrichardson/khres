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

// A generator that writes a setter's value owns nothing else of its line, so
// a change to another comment there shows in the masked text.
func TestSourceSettersKeepComments(t *testing.T) {
	const setter = " # kpt-set: ${https://packages.wolfi.dev/os?name=git}\n"

	masked, err := maskSetters("- G: 1.0-r0 # held back"+setter, NamesSource)
	if err != nil {
		t.Fatal(err)
	}

	if want := "- G: " + declaration.Owned + " # held back" + setter; masked.Text != want {
		t.Errorf("masked text = %q, want %q", masked.Text, want)
	}
}

// Moving a setter's value leaves the masked text as it was, however the line's
// key is written, and the key as written stays in it.
func TestSourceSettersMaskMoved(t *testing.T) {
	const comment = " # kpt-set: ${https://packages.wolfi.dev/os?name=git}\n"

	for _, key := range []string{
		"G:", "  - G:", `"pkg:apk/wolfi/git":`, "'pkg:apk/wolfi/git':", `  - "a\"b: c":`, `"é":`, "G :",
	} {
		was, err := maskSetters(key+" \"1.0-r0\""+comment, NamesSource)
		if err != nil {
			t.Fatal(err)
		}

		if want := key + " " + declaration.Owned + comment; was.Text != want {
			t.Errorf("%s: masked text = %q, want %q", key, was.Text, want)
		}

		is, err := maskSetters(key+" 1.1-r0"+comment, NamesSource)
		if err != nil {
			t.Fatal(err)
		}

		if is.Text != was.Text {
			t.Errorf("%s: moving the value changed the masked text from %q to %q", key, was.Text, is.Text)
		}
	}
}
