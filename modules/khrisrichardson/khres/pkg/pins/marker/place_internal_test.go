// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package marker

import (
	"errors"
	"strings"
	"testing"
)

// Each pin of a Go file stands where its value does, inside the quotes and past a name
// before it, or is all its quotes hold when it is written with an escape.
func TestPlacedInGo(t *testing.T) {
	const contents = "package a\n\n// é is no pin.\nconst (\n" +
		"\té = `1.27.4-r0` // pin: pkg:apk/wolfi/go\n" +
		"\tzot = \"ghcr.io/a/zot:v2.1.0@sha256:" + sha256Hex +
		"\" // pin: pkg:oci/zot?repository_url=ghcr.io/a/zot\n" +
		"\tescaped = \"1\\x2e2\" // pin: pkg:npm/prettier\n)\n"

	placed, err := PlacedInGo(contents)
	if err != nil {
		t.Fatal(err)
	}

	want := []string{"1.27.4-r0", "v2.1.0@sha256:" + sha256Hex, `1\x2e2`}
	if len(placed) != len(want) {
		t.Fatalf("PlacedInGo = %+v, want %d pins", placed, len(want))
	}

	for i, p := range placed {
		if got := contents[p.From:p.To]; got != want[i] {
			t.Errorf("pin %d stands at %q, want %q", i, got, want[i])
		}
	}

	if p := placed[1]; p.Name != "ghcr.io/a/zot:" || contents[p.Start] != '"' ||
		contents[p.End-1] != '"' {
		t.Errorf("the image is named %q, in %s; want its repository, and its quotes", p.Name,
			contents[p.Start:p.End])
	}

	_, err = PlacedInGo("package a\n\n// pin: pkg:npm/prettier\n")
	if !errors.Is(err, errBeside) || !strings.HasPrefix(err.Error(), "line 3: ") {
		t.Errorf("PlacedInGo of a marker beside no value: %v, want line 3 and %v", err, errBeside)
	}
}

// Each pin of a YAML file stands where its value does, plain or in quotes, in any of its
// documents.
func TestPlacedInYAML(t *testing.T) {
	const contents = "é: 1.0-r0 # pin: pkg:apk/wolfi/git\n---\n- a: 'example.com/a:v1' " +
		"# pin: pkg:oci/a?repository_url=example.com/a\n"

	placed, err := PlacedInYAML(contents)
	if err != nil || len(placed) != 2 {
		t.Fatalf("PlacedInYAML = %+v, %v; want two pins", placed, err)
	}

	for i, want := range [][2]string{{"1.0-r0", "1.0-r0"}, {"v1", "'example.com/a:v1'"}} {
		p := placed[i]
		if got := [2]string{contents[p.From:p.To], contents[p.Start:p.End]}; got != want {
			t.Errorf("pin %d stands at %q, want %q", i, got, want)
		}
	}
}
