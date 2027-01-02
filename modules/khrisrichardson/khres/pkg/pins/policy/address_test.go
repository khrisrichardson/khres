// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package policy_test

import (
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
)

// An address is at a place or under it by whole path elements, and one that is no URL of a
// host is at none.
func TestIsAt(t *testing.T) {
	const place = "a.example/npm"

	for address, want := range map[string]bool{
		"https://a.example/npm":         true,
		"https://A.example:443/npm/x/":  true,
		"http://a.example:80/npm":       true,
		"https://a.example/npm/../x":    false,
		"https://a.example/npmx":        false,
		"https://a.example:80/npm":      false,
		"https://b.example/npm":         false,
		"https://a.example/npm/${NAME}": false,
		"https://a.example/npm%":        false,
	} {
		if got := policy.IsAt(address, place); got != want {
			t.Errorf("IsAt(%s, %s) = %t; want %t", address, place, got, want)
		}
	}

	if policy.IsAt("a.example/npm", "") {
		t.Error("an address with no host is at a place of no name")
	}
}

// The groups are those that any rule names, each once, by name.
func TestPolicy_Groups(t *testing.T) {
	const rule = "- {description: why, matchDepNames: ['pkg:npm/**'], groupName: "

	p := read(t, "packageRules:\n"+rule+"b}\n"+rule+"a}\n"+rule+"null}\n"+rule+"b}\n"+
		"- {description: why, matchDepNames: ['pkg:npm/**'], allowedVersions: '*'}\n")
	if got := p.Groups(); !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("Groups = %q; want a and b", got)
	}

	if got := read(t, "").Groups(); len(got) != 0 {
		t.Errorf("Groups without a rule = %q", got)
	}
}

// A context given no policy names no registry.
func TestRegistryFor_Nil(t *testing.T) {
	if got, ok := policy.RegistryFor(policy.With(t.Context(), nil), npmTool); ok {
		t.Errorf("RegistryFor = %q; want none", got)
	}
}
