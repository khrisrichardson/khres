// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package registry

import (
	"encoding/json"
	"maps"
	"strings"
	"testing"
)

func TestURL(t *testing.T) {
	t.Setenv("npm_config_registry", "")
	t.Setenv("NPM_CONFIG_REGISTRY", "")

	if got := (&Registry{}).url(); got != Default {
		t.Errorf("no setting: %q, want %q", got, Default)
	}

	t.Setenv("NPM_CONFIG_REGISTRY", "https://upper.example")

	if got := (&Registry{}).url(); got != "https://upper.example" {
		t.Errorf("NPM_CONFIG_REGISTRY: %q", got)
	}

	t.Setenv("npm_config_registry", "https://lower.example")

	if got := (&Registry{}).url(); got != "https://lower.example" {
		t.Errorf("npm_config_registry is npm's spelling and wins: %q", got)
	}

	if got := (&Registry{URL: "https://field.example"}).url(); got != "https://field.example" {
		t.Errorf("URL wins over the environment: %q", got)
	}
}

func TestLatest(t *testing.T) {
	const (
		v200 = "2.0.0"
		doc  = `{"dist-tags": {"latest": "2.0.0", "next": "3.0.0-rc.1"},
		"versions": {"1.0.0": {"bin": {"widget": "a.js"}},
			"2.0.0": {"bin": {"widget": "a.js", "widget-server": "b.js"}}}}`
	)
	for _, tc := range []struct {
		doc, bin, want, fails string
	}{
		{doc: doc, bin: "widget", want: v200},
		{doc: doc, want: v200},
		{doc: doc, bin: "other", fails: "only [widget widget-server]"},
		{doc: `{"dist-tags": {}, "versions": {}}`, fails: "no latest version"},
		{doc: `{"dist-tags": {"latest": "9.9.9"}, "versions": {}}`, fails: "no latest version"},
		// A deprecated latest gives way to the highest stable version in good standing.
		{doc: `{"dist-tags": {"latest": "3.0.0"}, "versions": {
			"1.0.0": {}, "2.0.0": {}, "2.1.0": {"deprecated": "broken"},
			"3.0.0": {"deprecated": "broken"}, "4.0.0-rc.1": {}}}`, want: v200},
		// With no stable version in good standing, the highest pre-release.
		{doc: `{"dist-tags": {"latest": "1.0.0"}, "versions": {
			"1.0.0": {"deprecated": "x"}, "2.0.0-rc.1": {}, "2.0.0-rc.2": {}}}`, want: "2.0.0-rc.2"},
		// With no latest dist-tag, the same.
		{doc: `{"dist-tags": {}, "versions": {"1.2.3": {}, "1.10.0": {}}}`, want: "1.10.0"},
		{
			doc:   `{"dist-tags": {"latest": "1.0.0"}, "versions": {"1.0.0": {"deprecated": "x"}}}`,
			fails: "no version that is not deprecated",
		},
	} {
		var d Document
		if err := json.Unmarshal([]byte(tc.doc), &d); err != nil {
			t.Fatal(err)
		}

		got, err := d.Latest(tc.bin)
		if tc.fails != "" {
			if err == nil || !strings.Contains(err.Error(), tc.fails) {
				t.Errorf("bin %q: got %q, %v; want an error with %q", tc.bin, got, err, tc.fails)
			}

			continue
		}

		if err != nil || got != tc.want {
			t.Errorf("bin %q: got %q, %v; want %q", tc.bin, got, err, tc.want)
		}
	}
}

// A script alone is the executable of the package's own name, and a bin that npm reads
// nothing from keeps no other version from being read.
func TestVersionBin(t *testing.T) {
	const script = "./bin/a.js"

	var d Document
	if err := json.Unmarshal([]byte(`{"versions": {
		"1.0.0": {"name": "@o/tool", "bin": "`+script+`"},
		"1.1.0": {"name": "tool", "bin": "`+script+`", "deprecated": "broken"},
		"1.2.0": {"name": "@o/tool", "bin": {"other": "`+script+`"}},
		"1.3.0": {"name": "@o/tool", "bin": ["`+script+`"]},
		"1.4.0": {"name": "@o/tool"}}}`), &d); err != nil {
		t.Fatal(err)
	}

	for version, want := range map[string]Version{
		"1.0.0": {Bin: map[string]string{"tool": script}},
		"1.1.0": {Bin: map[string]string{"tool": script}, Deprecated: "broken"},
		"1.2.0": {Bin: map[string]string{"other": script}},
		"1.3.0": {},
		"1.4.0": {},
	} {
		got := d.Versions[version]
		if !maps.Equal(got.Bin, want.Bin) || got.Deprecated != want.Deprecated {
			t.Errorf("version %s = %+v, want %+v", version, got, want)
		}
	}
}
