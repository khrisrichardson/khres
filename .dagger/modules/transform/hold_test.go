// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/toolchains/kptdev/krm-functions-catalog/pkg/setters"
)

const (
	heldImage = "ghcr.io/siderolabs/image-factory"
	unmoved   = "v1"
)

func TestMovedSetters(t *testing.T) {
	was := map[string]string{heldImage: "v1.8.0@sha256:a", "b": unmoved, "gone": unmoved}

	now := map[string]string{heldImage: "v1.9.0@sha256:b", "b": unmoved, "new": unmoved}
	if got := movedSetters(was, now); !slices.Equal(got, []string{heldImage}) {
		t.Errorf("movedSetters = %q, want only %s", got, heldImage)
	}
}

func TestSamePin(t *testing.T) {
	for s, want := range map[string]bool{
		heldImage:              true,
		heldImage + "@digest":  true,
		heldImage + "?asset":   true,
		heldImage + "-builder": false,
		"ghcr.io/siderolabs":   false,
	} {
		if got := samePin(heldImage, s); got != want {
			t.Errorf("samePin(%q) = %v, want %v", s, got, want)
		}
	}
}

// TestWriteHeldSetter writes a setter of a template that names two, and leaves
// the other as it stands, since hold writes only the setters of held pins.
func TestWriteHeldSetter(t *testing.T) {
	contents := "image: registry.example/app:v2@sha256:new # kpt-set: " +
		"registry.example/app:${git}@${registry.example/app@digest}\n"

	got, _, err := setters.Default.Write(contents,
		map[string]string{"registry.example/app@digest": "sha256:old"})
	if err != nil {
		t.Fatal(err)
	}

	want := "image: registry.example/app:v2@sha256:old # kpt-set: " +
		"registry.example/app:${git}@${registry.example/app@digest}\n"
	if got != want {
		t.Errorf("setters.Write =\n%s\nwant\n%s", got, want)
	}
}
