// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"testing"

	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
)

const (
	factory  = "ghcr.io/siderolabs/image-factory"
	engine   = "dagger.toml"
	shellchk = "https://github.com/koalaman/shellcheck/releases/latest/download/" +
		"shellcheck-*.linux.x86_64.tar.gz"
	digestHex = "763e3a73a1a700fc729238c7220c78d7d31143fce53800f7345211edf8cc89d7"
)

func TestCandidates(t *testing.T) {
	var pins []khrespins.Pin

	for _, line := range []string{
		"A: v1.9.0@sha256:" + digestHex + " # kpt-set: ${" + factory + "}",
		"B: v1.9.0@sha256:" + digestHex + " # kpt-set: ${" + factory + "}",
		"engine: registry.dagger.io/engine:v1@sha256:" + digestHex +
			" # kpt-set: registry.dagger.io/engine:${" + engine + "}@${" + engine + "@digest}",
		"C: v0.12.0@sha256:" + digestHex + " # kpt-set: ${" + shellchk + "}",
		"D: shellcheck-v0.12.0.linux.x86_64.tar.gz # kpt-set: ${" + shellchk + "?asset}",
		"E: v2@sha256:" + digestHex + " # kpt-set: ${ghcr.io/siderolabs/talos}",
	} {
		ps, ok := khrespins.Parse(line)
		if !ok {
			t.Fatalf("Parse(%q) failed", line)
		}

		pins = append(pins, ps...)
	}

	got, err := candidates(pins, []string{factory, engine, engine + "@digest", shellchk})
	if err != nil {
		t.Fatal(err)
	}

	if len(got) != 3 {
		t.Fatalf("candidates = %+v, want 3", got)
	}

	wantRef := factory + ":v1.9.0@sha256:" + digestHex
	if got[0].ref != wantRef || !slices.Equal(got[0].setters, []string{factory}) {
		t.Errorf("image candidate = %+v", got[0])
	}

	if !slices.Equal(got[1].setters, []string{engine, engine + "@digest"}) {
		t.Errorf("embedded image candidate = %+v, want both of its setters", got[1])
	}

	if got[2].asset == nil || got[2].asset.Name != "shellcheck-v0.12.0.linux.x86_64.tar.gz" ||
		!slices.Equal(got[2].setters, []string{shellchk}) {
		t.Errorf("release asset candidate = %+v", got[2])
	}
}
