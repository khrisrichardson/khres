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

	_, err = PlacedInGo("package a\n\n// pin: pkg:npm/prettier\n")
	if !errors.Is(err, errBeside) || !strings.HasPrefix(err.Error(), "line 3: ") {
		t.Errorf("PlacedInGo of a marker beside no value: %v, want line 3 and %v", err, errBeside)
	}
}
