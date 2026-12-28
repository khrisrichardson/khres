// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package pins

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
		talosSetter:           true,
		talosSetter + "?next": true,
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

// The file a value follows is that of a setter on its own line, wherever in the
// setters it stands, and a value whose setter names a source follows none.
func TestFollowed(t *testing.T) {
	const contents = "a: v1 # kpt-set: ${ghcr.io/o/x}\n" +
		"b: ghcr.io/o/x:v1 # kpt-set: ghcr.io/o/x:${dagger.toml}\n" +
		"c: v1\n" +
		"d: v2-v1 # kpt-set: ${ghcr.io/o/x}-${schematic.yaml@digest}"

	for line, want := range []string{"", "", "dagger.toml", "", "schematic.yaml", ""} {
		if got, ok := Followed(contents, line); got != want || ok != (want != "") {
			t.Errorf("Followed(%d) = %q, %v; want %q", line, got, ok, want)
		}
	}
}
