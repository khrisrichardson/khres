// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package updates

import (
	"errors"
	"fmt"
	"maps"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"

	"dagger/transform/marked"
)

const (
	widget = "https://www.npmjs.com/package/widget"
	other  = "https://www.npmjs.com/package/other"
	next   = "https://github.com/example/tool.git?next"
	// written is the package of the pin that a file of the workspace writes.
	written = "pkg:oci/engine?repository_url=registry.dagger.io/engine"
)

var digest = strings.Repeat("0", 64)

// files hold two pins of one npm package, a pin whose Transformer is explicit, and one
// written from a file.
var files = tree.Files{
	"a/env.yaml": pin("A", "pkg:npm/widget", widget) + pin("B", "pkg:npm/other", other),
	"b/env.yaml": pin("A", "pkg:npm/widget", widget) + pin("C", "pkg:github/example/tool", next) +
		"D: registry.dagger.io/engine:v1@sha256:" + digest + " # pin: " + written +
		" # kpt-set: registry.dagger.io/engine:${dagger.toml}@${dagger.toml@digest}\n",
}

// pin returns the line of an env.yaml that pins purl by setter.
func pin(key, purl, setter string) string {
	return key + ": 1.0.0 # pin: " + purl + " # kpt-set: ${" + setter + "}\n"
}

// rulesOf returns the rules of the policy whose packageRules are listed.
func rulesOf(t *testing.T, listed ...string) (string, error) {
	t.Helper()

	pins, err := marked.Read(t.Context(), files)
	if err != nil {
		t.Fatal(err)
	}

	var contents strings.Builder

	contents.WriteString("packageRules:\n")

	for _, rule := range listed {
		contents.WriteString("- {description: why, " + rule + "}\n")
	}

	p, err := policy.Read(contents.String())
	if err != nil {
		t.Fatal(err)
	}

	return Of(p, pins, []string{next}, func(days int) (string, error) {
		if days == 0 {
			return "", errors.New("no such day")
		}

		return fmt.Sprintf("%d days ago", days), nil
	})
}

// Each setter gets the rule of its pins, and one that no rule matches, or whose
// Transformer is explicit, gets none, though a pattern may cover it.
func TestOf(t *testing.T) {
	const every = `matchDepNames: ["pkg:*/**"], allowedVersions: "*"`

	for name, c := range map[string]struct {
		listed []string
		want   string
	}{
		"no rule": {nil, ""},
		"one pin": {
			[]string{`matchDepNames: [pkg:npm/other], allowedVersions: "< 2.0.0"`},
			`{"` + other + `":{"allowedVersions":"\u003c 2.0.0"}}`,
		},
		"every kind, and one of its own": {
			[]string{
				every,
				"matchDepNames: [pkg:npm/other], ignoreUnstable: false, minimumReleaseAge: 7 days",
			},
			`{"` + other + `":{"allowedVersions":"*","preReleases":true,` +
				`"releasedBefore":"7 days ago"},"` + widget + `":{"allowedVersions":"*"}}`,
		},
	} {
		if got, err := rulesOf(t, c.listed...); err != nil || got != c.want {
			t.Errorf("%s: %s, %v; want %s", name, got, err, c.want)
		}
	}
}

// A rule with nothing to move fails, as does one that tells two pins of one source
// apart, which names both files and both rules.
func TestOfRefuses(t *testing.T) {
	for name, c := range map[string]struct {
		rule string
		want []string
	}{
		"a misspelled name": {
			`matchDepNames: [pkg:npm/wigdet], allowedVersions: "*"`,
			[]string{File + `: packageRules[0] (why): "pkg:npm/wigdet" names no pin's package`},
		},
		"a pin with its own Transformer": {
			`matchDepNames: [pkg:github/example/tool], allowedVersions: "*"`,
			[]string{File, "a Transformer of their own", `"pkg:github/example/tool"`},
		},
		"a pin written from a file": {
			`matchDepNames: [pkg:npm/other, "` + written + `"], allowedVersions: "*"`,
			[]string{File, "written from a file", written},
		},
		"two pins of one source": {
			`matchDepNames: [pkg:npm/widget], matchFileNames: [b/env.yaml], allowedVersions: "*"`,
			[]string{widget, "in a/env.yaml, no rule", `in b/env.yaml, {"allowedVersions":"*"}`},
		},
		"an age with no cutoff": {
			"matchDepNames: [pkg:npm/other], minimumReleaseAge: 0 days", []string{"no such day"},
		},
	} {
		got, err := rulesOf(t, c.rule)
		if err == nil || got != "" {
			t.Errorf("%s: %s, %v; want an error alone", name, got, err)

			continue
		}

		for _, want := range c.want {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%s: %v; want it to say %q", name, err, want)
			}
		}
	}
}

// The policy is read from its file, and a workspace without one has no rules. The
// workspace's own Transformers are the ones it leaves out.
func TestRead(t *testing.T) {
	now := func(int) (string, error) { return "now", nil }

	if got, err := Read(t.Context(), files, now); err != nil || got != "" {
		t.Errorf("without a policy: %s, %v", got, err)
	}

	stated := tree.Files{
		"c/tool.yaml": "apiVersion: github.com/v1alpha1\nkind: Transformer\n" +
			"metadata:\n  name: " + next + "\n",
		File: "packageRules:\n- description: why\n  matchDepNames: [\"pkg:*/**\"]\n" +
			"  minimumReleaseAge: 1 days\n",
	}
	maps.Copy(stated, files)

	want := `{"` + other + `":{"releasedBefore":"now"},"` + widget + `":{"releasedBefore":"now"}}`
	if got, err := Read(t.Context(), stated, now); err != nil || got != want {
		t.Errorf("Read = %s, %v; want %s", got, err, want)
	}

	stated[File] = "enabled: true\n"
	if got, err := Read(t.Context(), stated, now); err == nil ||
		!strings.HasPrefix(err.Error(), File+": ") {
		t.Errorf("Read of an option that is not a rule's = %s, %v", got, err)
	}
}
