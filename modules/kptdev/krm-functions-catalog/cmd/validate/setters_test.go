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

// A policy is one only when a Transformer is named by it, whichever part of its
// value the setter selects; a query is part of its source, not a policy.
func TestUndefined(t *testing.T) {
	const (
		talos   = "https://github.com/siderolabs/talos.git"
		commit  = "?ref/hash/string"
		minor   = "?semver/minor"
		typoKey = "TYPO"
	)

	pins := []khrespins.Pin{
		{File: firstFile, Key: "STABLE", Setter: talos},
		{File: firstFile, Key: "STABLE", Setter: talos + commit},
		{File: firstFile, Key: "NEXT", Setter: talos + "?next"},
		{File: firstFile, Key: "NEXT", Setter: talos + "?next" + commit},
		{File: firstFile, Key: "MINOR", Setter: talos + minor},
		{File: firstFile, Key: "MINOR", Setter: talos + "?next" + minor},
		{File: firstFile, Key: "GIT", Setter: "https://packages.wolfi.dev/os?name=git"},
		{File: firstFile, Key: "D", Setter: "dagger.toml@digest"},
		{File: secondFile, Key: typoKey, Setter: talos + "?nxet"},
		{File: secondFile, Key: typoKey, Setter: talos + "?nxet" + commit},
		{File: secondFile, Key: typoKey, Setter: talos + "?nxet" + minor},
	}

	typo := func(setter string) finding {
		return finding{file: secondFile, message: typoKey + ": ${" + setter + "} follows policy " +
			`"nxet", but no Transformer is named ` + talos + "?nxet"}
	}
	want := []finding{
		typo(talos + "?nxet"), typo(talos + "?nxet" + commit), typo(talos + "?nxet" + minor),
	}

	// The repository's own Transformer defines no policy but its default.
	defined := map[string]bool{talos: true, talos + "?next": true}
	if got := undefined(pins, defined); !slices.Equal(got, want) {
		t.Errorf("undefined = %q, want %q", got, want)
	}
}
