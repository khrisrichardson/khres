// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// The pins and purls the Sources tests read and write, beside installs_test.go's
// gitPin and sourcePin.
const (
	nextSetter = "https://github.com/siderolabs/talos.git?next"
	nextPin    = "NEXT: v1.15.0-rc.0 # kpt-set: ${" + nextSetter + "}"
	// nextBuild pins the tag's commit too, as a build from source does.
	nextBuild = "NEXT: v1.15.0-rc.0@sha1:0589c17680e5eeec00006e2f441222b0f18c7ee9 # kpt-set: ${" +
		nextSetter + "}@sha1:${" + nextSetter + commitSuffix + "}"
	gitPurl   = "pkg:apk/wolfi/git"
	talosPurl = "pkg:github/siderolabs/talos"
)

// lines returns pins as the lines of an env.yaml.
func lines(pins ...string) string {
	return strings.Join(pins, "\n") + "\n"
}

// A module requires each source its env.yaml pins, but the CLI its tool.yaml
// installs, and names a policy that is not the default.
func TestSourcesOf(t *testing.T) {
	for _, c := range []struct {
		name, env, cli string
		requires       []string
		policies       map[string]string
	}{
		{name: "hand-written", env: lines(gitPin, sourcePin), requires: []string{gitPurl, talosPurl}},
		{name: "tool module", env: lines(gitPin, sourcePin), cli: talosPurl, requires: []string{gitPurl}},
		{name: "only its CLI", env: lines(sourcePin), cli: talosPurl, requires: []string{}},
		{
			name: "policy", env: lines(gitPin, nextPin), requires: []string{gitPurl, talosPurl},
			policies: map[string]string{talosPurl: "next"},
		},
		{
			name: "policy of a source build", env: lines(nextBuild), requires: []string{talosPurl},
			policies: map[string]string{talosPurl: "next"},
		},
	} {
		s, err := sourcesOf(c.env, c.cli, map[string]bool{nextSetter: true})
		if err != nil {
			t.Errorf("%s: %v", c.name, err)

			continue
		}

		if !slices.Equal(s.Requires, c.requires) || !maps.Equal(s.Policies, c.policies) {
			t.Errorf("%s: got %+v; want requires %v, policies %v", c.name, s, c.requires, c.policies)
		}
	}
}

// What sources.yaml cannot say faithfully fails rather than being dropped.
func TestSourcesOfRefuses(t *testing.T) {
	for _, c := range []struct{ name, env, cli string }{
		{name: "no source", env: "V: x # kpt-set: ${dagger.toml@digest}\n"},
		{name: "CLI not pinned", env: lines(gitPin), cli: talosPurl},
		{name: "two policies", env: lines(sourcePin, nextPin)},
		{name: "CLI by policy", env: lines(nextPin), cli: talosPurl},
	} {
		if s, err := sourcesOf(c.env, c.cli, map[string]bool{nextSetter: true}); err == nil {
			t.Errorf("%s: got %+v; want an error", c.name, s)
		}
	}

	for _, pin := range []string{nextPin, nextBuild} {
		if s, err := sourcesOf(lines(pin), "", map[string]bool{}); err == nil {
			t.Errorf("%s: a policy no Transformer defines: got %+v; want an error", pin, s)
		}
	}
}

// An explicit Transformer is found by its kind in any YAML file the pin
// transformers read, and a document of another kind is not, whatever its path.
func TestDefinedTransformers(t *testing.T) {
	source := tree.Files{
		"modules/a/pins/policies.yml": "apiVersion: git.git.khres.dev/v1alpha1\n" +
			"kind: Transformer\nmetadata:\n  name: " + nextSetter + "\n",
		"modules/b/krm/transformers/khres.dev/git/git/resources.yaml": "apiVersion: v1\n" +
			"kind: ConfigMap\nmetadata:\n  name: other\n---\n" +
			"apiVersion: git.git.khres.dev/v1alpha1\nkind: Transformer\nmetadata:\n" +
			"  name: " + nextSetter + "\n",
	}

	defined, err := definedTransformers(t.Context(), source)
	if err != nil || !maps.Equal(defined, map[string]bool{nextSetter: true}) {
		t.Errorf("definedTransformers = %v, %v; want {%s}", defined, err, nextSetter)
	}
}
