// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"testing"

	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
)

func TestUnnamed(t *testing.T) {
	const file = secondFile

	pins := []khrespins.Pin{
		{File: file, Key: "V", Setter: "https://github.com/siderolabs/talos.git?next"},
		{File: file, Key: "I", Setter: "registry.k8s.io/kube-apiserver"},
		{File: file, Key: "D", Setter: "dagger.toml@digest"},
		{File: firstFile, Key: "version", Setter: "kubernetes"},
	}

	want := []finding{{
		file:    firstFile,
		message: "version: ${kubernetes} names no source or file; name the source by its URL",
	}}
	if got := unnamed(pins); !slices.Equal(got, want) {
		t.Errorf("unnamed = %q, want %q", got, want)
	}
}
