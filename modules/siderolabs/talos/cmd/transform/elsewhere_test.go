// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import "testing"

// The key the declaration owns, which only a literal can state, is the key
// BuiltElsewhere writes for a module of any name.
func TestSettingKeys(t *testing.T) {
	if got := settingKey("*"); got != settingKeys {
		t.Errorf("settingKey(*) = %s, want %s", got, settingKeys)
	}
}

// Dagger writes the setting as a list to a module that takes it, and as one
// string to a module that has no such argument.
func TestTakesList(t *testing.T) {
	const table = "[modules.renamed.settings]\nbuiltElsewhere = "

	for value, want := range map[string]bool{
		`["fleets/a"]`:     true,
		`"[\"fleets/a\"]"`: false,
	} {
		if got := takesList(table+value+"\n", "renamed"); got != want {
			t.Errorf("takesList(%s) = %v, want %v", value, got, want)
		}
	}
}

// A setting is removed only where it is set, an empty list or a value of
// another type too, since Dagger refuses to remove a key that is not there.
func TestIsSet(t *testing.T) {
	const module = "[modules.renamed]\nsource = \"modules/x\"\n"

	for config, want := range map[string]bool{
		module: false,
		module + "[modules.renamed.settings]\nother = 1\n":                        false,
		module + "[modules.other.settings]\nbuiltElsewhere = [\"a\"]\n":           false,
		module + "[modules.renamed.settings]\nbuiltElsewhere = [\"a\"]\n":         true,
		module + "[modules.renamed.settings]\nbuiltElsewhere = []\n":              true,
		module + "[modules.renamed.settings]\nbuiltElsewhere = \"[\\\"a\\\"]\"\n": true,
	} {
		if got := isSet(config, "renamed"); got != want {
			t.Errorf("isSet(%q) = %v, want %v", config, got, want)
		}
	}
}
