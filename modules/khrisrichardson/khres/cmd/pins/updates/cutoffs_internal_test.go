// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package updates

import (
	"maps"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
)

const (
	widget = "https://www.npmjs.com/package/widget"
	other  = "https://www.npmjs.com/package/other"
	next   = "https://github.com/example/tool.git?next"
	// written is the package of the pin that a file of the workspace writes.
	written = "pkg:oci/engine?repository_url=registry.dagger.io/engine"

	aFile, bFile, toolFile = "a/env.yaml", "b/env.yaml", "c/tool.yaml"

	latest = "latest"
	// belowTwo is a range that a rule states.
	belowTwo = "< 2.0.0"
	// notARule is a policy with an option that is not a rule's.
	notARule = "enabled: true\n"
)

var digest = strings.Repeat("0", 64)

// files hold two pins of one npm package, a pin whose Transformer is explicit, and one
// written from a file.
var files = tree.Files{
	aFile: pin("A", "pkg:npm/widget", widget) + pin("B", "pkg:npm/other", other),
	bFile: pin("A", "pkg:npm/widget", widget) + pin("C", "pkg:github/example/tool", next) +
		"D: registry.dagger.io/engine:v1@sha256:" + digest + " # pin: " + written +
		" # kpt-set: registry.dagger.io/engine:${dagger.toml}@${dagger.toml@digest}\n",
}

// pin returns the line of an env.yaml that pins purl by setter.
func pin(key, purl, setter string) string {
	return key + ": 1.0.0 # pin: " + purl + " # kpt-set: ${" + setter + "}\n"
}

// Each pin's cutoff is that of the days its rule states, or of the workspace's, 3 where the
// policy states none. A pin whose Transformer is explicit has the workspace's, though a rule
// covers it too.
func TestCutoffs(t *testing.T) {
	stated := tree.Files{
		toolFile: "apiVersion: github.com/v1alpha1\nkind: Transformer\n" +
			"metadata:\n  name: " + next + "\n",
		File: "packageRules:\n- description: why\n  matchDepNames: [pkg:npm/widget, " +
			"\"pkg:github/**\"]\n" +
			"  minimumReleaseAge: 7 days\n",
	}
	maps.Copy(stated, files)

	rules := stated[File]

	for age, workspace := range map[string]int{
		"": 3, "minimumReleaseAge: 14 days\n": 14, "minimumReleaseAge: 0 days\n": 0,
	} {
		stated[File] = age + rules

		cutoffOf, err := Cutoffs(t.Context(), stated, passes)
		if err != nil {
			t.Fatal(err)
		}

		for pin, days := range map[marker.Pin]int{
			{File: aFile, Line: 1}: 7, {File: aFile, Line: 2}: workspace,
			{File: bFile, Line: 1}: 7, {File: bFile, Line: 2}: workspace,
		} {
			if got, want := cutoffOf(&pin), passes.AddDate(0, 0, -days); !got.Equal(want) {
				t.Errorf("under %q, %s:%d has the cutoff %s; want %s", age, pin.File, pin.Line, got, want)
			}
		}
	}
}
