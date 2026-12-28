// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
)

// moved lists, by name, each package added, removed or at another version, and
// nothing for one that stayed.
func TestMoved(t *testing.T) {
	before := map[string]string{"busybox": "1.37.0-r1", "glibc": "2.42-r3", "gone": "1-r0"}
	after := map[string]string{"busybox": "1.37.0-r1", "glibc": "2.42-r4", "new": "2-r0"}

	want := "glibc 2.42-r3 → 2.42-r4\ngone removed, was 1-r0\nnew added at 2-r0\n"
	if got := moved(before, after); got != want {
		t.Errorf("moved = %q, want %q", got, want)
	}

	if got := moved(before, before); got != "" {
		t.Errorf("moved with nothing moved = %q", got)
	}
}

// The base a file pins is read by its marker, in YAML and in Go, and one that pins none
// is named, with the marker it wants.
func TestBaseOf(t *testing.T) {
	value := "latest@sha256:" + strings.Repeat("0f", 32)

	for name, contents := range map[string]string{
		"env.yaml":  "BASE: " + value + " " + marker.Key.Comment(basePurl) + "\n",
		"pinned.go": "package main\n\nconst base = \"" + value + "\" // pin: " + basePurl + "\n",
	} {
		marked, err := marker.Read(name, contents)
		if err != nil {
			t.Fatal(err)
		}

		if got, err := baseOf(name, marked); err != nil || got != value {
			t.Errorf("baseOf %s = %q, %v; want %q", name, got, err, value)
		}
	}

	if _, err := baseOf("old.txt", nil); err == nil ||
		!strings.Contains(err.Error(), "old.txt pins no") || !strings.Contains(err.Error(), basePurl) {
		t.Errorf("baseOf a file with no pin = %v; want it named, and the marker", err)
	}
}
