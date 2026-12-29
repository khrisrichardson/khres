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

// Pins of one package wait when a rule says so of any of them, whatever else says which
// versions they may move to, and what the lookup does with them stays the same.
func TestApproval(t *testing.T) {
	const rule = "- description: a step moves it\n  dependencyDashboardApproval: true\n  "

	stated := tree.Files{
		toolFile: "apiVersion: github.com/v1alpha1\nkind: Transformer\n" +
			"metadata:\n  name: " + next + "\n",
		File: "packageRules:\n" + rule + "matchDepNames: [pkg:github/example/tool, \"" + written +
			"\"]\n" + rule + "matchDepNames: [pkg:npm/widget]\n  matchFileNames: [" + aFile + "]\n",
	}
	maps.Copy(stated, files)

	approval, err := Approval(t.Context(), stated, passes)
	if err != nil {
		t.Fatal(err)
	}

	at := func(purl, file string) marker.Pin { return marker.Pin{Purl: purl, File: file} }
	widgetA, widgetB := at("pkg:npm/widget", aFile), at("pkg:npm/widget", bFile)

	for name, c := range map[string]struct {
		of    []marker.Pin
		waits bool
	}{
		"in the rule's file":            {[]marker.Pin{widgetA}, true},
		"in another":                    {[]marker.Pin{widgetB}, false},
		"in both":                       {[]marker.Pin{widgetB, widgetA}, true},
		"with a Transformer of its own": {[]marker.Pin{at("pkg:github/example/tool", bFile)}, true},
		"written from a file":           {[]marker.Pin{at(written, bFile)}, true},
		"of a package no rule is about": {[]marker.Pin{at("pkg:npm/other", aFile)}, false},
	} {
		if why := approval(c.of); strings.HasSuffix(why, "approve: a step moves it") != c.waits {
			t.Errorf("a pin %s: Approval = %q; want it to wait: %v", name, why, c.waits)
		}
	}

	read := func(source tree.Files) string {
		rules, err := Read(t.Context(), source, passes, nil)
		if err != nil {
			t.Fatal(err)
		}

		return rules
	}

	with := read(stated)
	delete(stated, File)

	if without := read(stated); with != without {
		t.Errorf("the lookup's rules are %s; want those without the policy, %s", with, without)
	}

	stated[File] = notARule
	if _, err := Approval(t.Context(), stated, passes); err == nil {
		t.Error("Approval of an option that is not a rule's: want an error")
	}
}
