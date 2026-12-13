// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/workspace"
)

func TestUnnamed(t *testing.T) {
	const file = "a.yaml"

	pins := []workspace.Pin{
		{File: file, Key: "V", Setter: "https://github.com/siderolabs/talos.git?next"},
		{File: file, Key: "I", Setter: "registry.k8s.io/kube-apiserver"},
		{File: file, Key: "D", Setter: "dagger.toml@digest"},
		{File: "b.yaml", Key: "version", Setter: "kubernetes"},
	}

	want := []string{"b.yaml: version: ${kubernetes}"}
	if got := unnamed(pins); !slices.Equal(got, want) {
		t.Errorf("unnamed = %q, want %q", got, want)
	}
}
