// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package marker

import (
	"errors"
	"slices"
	"testing"

	"github.com/hashicorp/hcl/v2"
	"github.com/khrisrichardson/khres/modules/yaml/go-yaml/pkg/inplace"
	"github.com/moby/buildkit/frontend/dockerfile/parser"
)

// errRead is an error of a parser, which says no line itself.
var errRead = errors.New("it is no such file")

// A word is found where it stands by itself and in no comment, and one of no text at the
// first place that no other word takes, the end too.
func TestWords(t *testing.T) {
	const word = "ab"

	for _, c := range []struct {
		contents, word string
		at             int
	}{
		{word, word, 0},
		{"xab abx ab", word, 8},
		{"c # ab\n b\n", word, 4},
		{"# ab is\n ab\n", word, 9},
		{"xab", word, -1},
		{"a ", "", 2},
		{"a", "", -1},
	} {
		w := words{contents: c.contents, end: len(c.contents)}

		at, ok := w.next(c.word)
		if ok != (c.at >= 0) || ok && at != c.at {
			t.Errorf("%q in %q is at %d, %t; want %d", c.word, c.contents, at, ok, c.at)
		}
	}
}

// Only quotes around a whole word are left out of it, and one that holds another is not
// plain.
func TestQuotes(t *testing.T) {
	for raw, want := range map[string]struct {
		value string
		plain bool
	}{
		`a`: {"a", true}, `"b"`: {"b", true}, `'c'`: {"c", true}, `""`: {"", true},
		`"`: {`"`, false}, `"d`: {`"d`, false}, `e"`: {`e"`, false},
	} {
		if got, plain := unquoted(raw); got != want.value || plain != want.plain {
			t.Errorf("unquoted(%s) = %q, %t; want %+v", raw, got, plain, want)
		}
	}

	for raw, want := range map[string]struct {
		value string
		plain bool
	}{
		`"f"`: {"f", true}, `""`: {"", true}, `g`: {}, `"`: {}, `"h`: {}, `i"`: {},
	} {
		if got, plain := hclString(raw); got != want.value || plain != want.plain {
			t.Errorf("hclString(%s) = %q, %t; want %+v", raw, got, plain, want)
		}
	}
}

// What a parser refuses is named by its line, and by none when the parser gives no place.
func TestUnreadable(t *testing.T) {
	third := hcl.Range{Start: hcl.Pos{Line: 3}}
	placed := &parser.LocationError{}

	if err := parser.WithLocation(errRead, nil); !errors.As(err, &placed) {
		t.Fatalf("%v is not at a place", err)
	}

	nowhere := *placed
	nowhere.Locations = nil

	for name, c := range map[string]struct {
		err  error
		want string
	}{
		"a Dockerfile's line": {
			dockerfileError(parser.WithLocation(errRead, []parser.Range{{Start: parser.Position{Line: 3}}})),
			"read the Dockerfile: line 3: " + errRead.Error(),
		},
		"a Dockerfile's error alone": {
			dockerfileError(errRead), "read the Dockerfile: " + errRead.Error(),
		},
		"a Dockerfile's empty place": {
			dockerfileError(placed), "read the Dockerfile: " + errRead.Error(),
		},
		"a Dockerfile's error at no place": {
			dockerfileError(&nowhere), "read the Dockerfile: " + errRead.Error(),
		},
		"HCL's first error with a line": {
			hclError(hcl.Diagnostics{
				{Severity: hcl.DiagWarning, Summary: "a warning", Subject: &hcl.Range{}},
				{Severity: hcl.DiagError, Summary: "no place"},
				{Severity: hcl.DiagError, Summary: "a", Detail: "b", Subject: &third},
			}), "line 3: read the HCL: a: b",
		},
	} {
		if c.err.Error() != c.want {
			t.Errorf("%s = %q; want %q", name, c.err, c.want)
		}
	}
}

// Values are in the order of their places, whatever order a parser gives them in.
func TestOrder(t *testing.T) {
	values, err := hclTexts("c = \"1\"\nx {\n  a = \"2\"\n}\nb = \"3\"\n")
	if got := symbolsOf(values); err != nil || !slices.Equal(got, []string{"c", "x.a", "b"}) {
		t.Errorf("values of HCL = %q, %v", got, err)
	}

	values, _, err = shellTexts("cat <<E; A=1\n$(B=2)\nE\n")
	if got := symbolsOf(values); err != nil || !slices.Equal(got, []string{"A", "B"}) {
		t.Errorf("values of a script = %q, %v", got, err)
	}
}

// symbolsOf returns the symbol of each of values.
func symbolsOf(values []text) []string {
	symbols := make([]string, len(values))
	for i := range values {
		symbols[i] = values[i].symbol
	}

	return symbols
}

// A variable loses the quotes around it and its name alone, and no other character that it
// starts and ends with.
func TestVariables(t *testing.T) {
	type variable struct {
		symbol, value string
		offset        int
	}

	const given = `"A=1" BcB=B "C=2 " 'D=3'`

	values := variablesOf(given, 0, given, "E")
	got := make([]variable, len(values))

	for i, v := range values {
		got[i] = variable{v.symbol, v.value, v.offset}
	}

	want := []variable{
		{"E.A", "1", 3}, {"E.BcB", "B", 10}, {`E."C`, "2", 15}, {`E."`, "", 18}, {"E.D", "3", 22},
	}
	if !slices.Equal(got, want) {
		t.Errorf("variables = %+v; want %+v", got, want)
	}
}

// A value that does not fit on its line, as it was or as it would be, is not written.
func TestHeld_Write_OneLine(t *testing.T) {
	for name, c := range map[string]struct {
		old  string
		fits bool
		want error
	}{
		"both fit":               {v1, true, nil},
		"it is on several lines": {"", true, errPlace},
		"it would be on several": {v1, false, errPlace},
		"neither fits":           {"", false, errPlace},
		"it is not where it was": {v2, true, errPlace},
	} {
		h := held{
			Version: v1, value: v1,
			token:   inplace.Replacement{Line: 1, Column: 1, Old: c.old},
			written: func(value string) (string, bool) { return value, c.fits },
		}

		if got, err := h.write(v1, &Pin{Version: v2}); !errors.Is(err, c.want) ||
			err == nil && got != v2 {
			t.Errorf("%s: write = %q, %v; want %v", name, got, err, c.want)
		}
	}
}

// A purl that names a version is no package's.
func TestCanonical_Version(t *testing.T) {
	if got, err := Canonical(npm + "@1.0.0"); err == nil {
		t.Errorf("Canonical = %s; want it refused for its version", got)
	}

	// A version beside one is said twice, and is no branch.
	want := errVersioned("pkg:github/o/r@v1.0.0", "v1.0.0").Error()

	_, err := Read(yamlFile, "a: v1.0.0 # pin: pkg:github/o/r@v1.0.0\n")
	if err == nil || err.Error() != yamlFile+": line 1: "+want {
		t.Errorf("Read = %v; want %s", err, want)
	}
}
