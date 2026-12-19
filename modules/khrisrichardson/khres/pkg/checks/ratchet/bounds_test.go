// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package ratchet

import (
	"reflect"
	"strings"
	"testing"
)

func TestWriteRead(t *testing.T) {
	for _, bounds := range []Bounds{
		{},
		{unknown: 0},
		{unknown: 5, oversized: 2},
		{"needs: quoting": 1, "#hash": 2, "123": 3, "true": 4},
	} {
		contents, err := Write(bounds)
		if err != nil {
			t.Fatalf("Write(%v): %v", bounds, err)
		}

		if !strings.HasPrefix(contents, header) {
			t.Errorf("Write(%v) = %q, want the header first", bounds, contents)
		}

		again, err := Write(bounds)
		if err != nil || again != contents {
			t.Errorf("Write(%v) twice = %q, then %q", bounds, contents, again)
		}

		got, err := Read(contents)
		if err != nil {
			t.Fatalf("Read(%q): %v", contents, err)
		}

		if !reflect.DeepEqual(got, bounds) {
			t.Errorf("Read(Write(%v)) = %v", bounds, got)
		}
	}
}

func TestWriteSorts(t *testing.T) {
	got, err := Write(Bounds{unknown: 1, oversized: 2})
	if err != nil {
		t.Fatal(err)
	}

	if want := header + "oversized: 2\nunknown: 1\n"; got != want {
		t.Errorf("Write = %q, want %q", got, want)
	}
}

func TestWriteErrors(t *testing.T) {
	for _, bounds := range []Bounds{{"": 1}, {unknown: -1}} {
		if got, err := Write(bounds); err == nil {
			t.Errorf("Write(%v) = %q, want an error", bounds, got)
		}
	}
}

func TestReadErrors(t *testing.T) {
	for _, contents := range []string{
		"unknown: [",
		"- unknown\n",
		"unknown\n",
		"unknown: -1\n",
		"unknown: 1.5\n",
		"unknown: many\n",
		"unknown: [1]\n",
		"unknown: !!str 1\n",
		"unknown: \"1\"\n",
		"unknown:\n",
		"\"\": 1\n",
		"unknown: 1\nunknown: 2\n",
		"&k unknown: 1\n*k : 2\n",
		"unknown: 1\n---\noversized: 2\n",
		"unknown: 1\n---\n- [\n",
	} {
		if got, err := Read(contents); err == nil {
			t.Errorf("Read(%q) = %v, want an error", contents, got)
		}
	}
}

func TestReadEmpty(t *testing.T) {
	for _, contents := range []string{"", header} {
		got, err := Read(contents)
		if err != nil || len(got) != 0 {
			t.Errorf("Read(%q) = %v, %v, want no bounds", contents, got, err)
		}
	}
}

// FuzzRead checks that whatever Read accepts, Write writes as a file that
// Read reads back as the same bounds.
func FuzzRead(f *testing.F) {
	f.Add(header + "oversized: 2\nunknown: 1\n")
	f.Add("unknown: 1\nunknown: 2\n")
	f.Add("a: 0x10\n")
	f.Add("a: 1\n---\nb: 2\n")
	f.Add("&k a: 1\n*k : 2\n")
	f.Add("a: &v 1\nb: *v\n")
	f.Add("<<: {a: 1}\n")

	f.Fuzz(func(t *testing.T, contents string) {
		bounds, err := Read(contents)
		if err != nil {
			return
		}

		written, err := Write(bounds)
		if err != nil {
			t.Fatalf("Write(Read(%q)) = %v", contents, err)
		}

		again, err := Read(written)
		if err != nil || !reflect.DeepEqual(again, bounds) {
			t.Fatalf("Read(Write(%v)) = %v, %v", bounds, again, err)
		}
	})
}
