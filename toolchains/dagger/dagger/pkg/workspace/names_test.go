// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package workspace

import "testing"

// The workspace files that setters in the tests name.
const (
	daggerTOML    = "dagger.toml"
	schematicYAML = "schematic.yaml"
)

func TestSetterFile(t *testing.T) {
	for setter, want := range map[string]string{
		daggerTOML:                 daggerTOML,
		"dagger.toml@digest":       daggerTOML,
		"dagger.toml@linux/amd64":  daggerTOML,
		schematicYAML:              schematicYAML,
		"kubernetes":               "",
		"docker.io/alpine:tag":     "",
		"https://github.com/a.git": "",
		"talos.git?next":           "",
	} {
		got, ok := SetterFile(setter)
		if got != want || ok != (want != "") {
			t.Errorf("SetterFile(%q) = %q, %v; want %q", setter, got, ok, want)
		}
	}
}

func TestNamesSource(t *testing.T) {
	for setter, want := range map[string]bool{
		"https://github.com/siderolabs/talos.git":                 true,
		"https://github.com/siderolabs/talos.git?next":            true,
		"https://github.com/siderolabs/talos.git?ref/hash/string": true,
		"https://packages.wolfi.dev/os?name=git":                  true,
		"registry.k8s.io/kube-apiserver":                          true,
		"docker.io/alpine:tag":                                    true,
		"localhost/app":                                           true,
		"localhost:5000/app":                                      true,
		"kubernetes":                                              false,
		"talos-next":                                              false,
		"org/app":                                                 false,
		daggerTOML:                                                false,
		"dagger.toml@digest":                                      false,
		"dagger.toml@linux/amd64":                                 false,
	} {
		if got := NamesSource(setter); got != want {
			t.Errorf("NamesSource(%q) = %v, want %v", setter, got, want)
		}
	}
}
