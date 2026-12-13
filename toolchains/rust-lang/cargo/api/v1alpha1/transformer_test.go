// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package v1alpha1

import (
	"strings"
	"testing"

	"sigs.k8s.io/kustomize/kyaml/fn/framework"
	"sigs.k8s.io/kustomize/kyaml/yaml"
)

func TestNameFromURL(t *testing.T) {
	for raw, want := range map[string]string{
		"https://crates.io/crates/taplo-cli":          crateName,
		"https://crates.io/crates/taplo-cli/":         crateName,
		"https://crates.io/crates/taplo-cli/versions": "",
		"https://crates.io/taplo-cli":                 "",
		"https://lib.rs/crates/taplo-cli":             "",
	} {
		got, err := NameFromURL(raw)
		if want == "" {
			if err == nil {
				t.Errorf("NameFromURL(%q) = %q, want an error", raw, got)
			}

			continue
		}

		if err != nil || got != want {
			t.Errorf("NameFromURL(%q) = %q, %v, want %q", raw, got, err, want)
		}
	}
}

func TestValidName(t *testing.T) {
	for name, want := range map[string]bool{
		crateName:               true,
		"serde_json":            true,
		"Inflector":             true,
		"1password":             false,
		"-dash":                 false,
		"with space":            false,
		"dot.ted":               false,
		"":                      false,
		strings.Repeat("a", 64): true,
		strings.Repeat("a", 65): false,
	} {
		if got := ValidName(name); got != want {
			t.Errorf("ValidName(%q) = %v, want %v", name, got, want)
		}
	}
}

// TestLoadFunctionConfig loads Transformers the way the batch processor does: validated
// against the CRD schema, defaulted, then validated by Validate.
func TestLoadFunctionConfig(t *testing.T) {
	const header = "apiVersion: cargo.rust-lang.khres.dev/v1alpha1\nkind: Transformer\nmetadata:\n"

	tests := map[string]struct {
		doc     string
		wantErr string
	}{
		"crate URL as the name": {
			doc: "  name: https://crates.io/crates/taplo-cli\n",
		},
		"name field": {
			doc: "  name: taplo\nspec:\n  crate: {name: taplo-cli}\n",
		},
		"no crate": {
			doc:     "  name: taplo\n",
			wantErr: "spec.crate.name",
		},
		"invalid name": {
			doc:     "  name: taplo\nspec:\n  crate: {name: 1password}\n",
			wantErr: "not a valid crate name",
		},
		"bad filter": {
			doc: "  name: taplo\nspec:\n  crate: {name: taplo-cli}\n" +
				"  filter:\n    regexp: {expr: '('}\n",
			wantErr: "spec.filter.regexp.expr",
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			tr := &Transformer{}

			err := framework.LoadFunctionConfig(yaml.MustParse(header+tt.doc), tr)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("LoadFunctionConfig() error = %v", err)
				}

				return
			}

			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("LoadFunctionConfig() error = %v, want one about %s", err, tt.wantErr)
			}
		})
	}
}

func TestIndexPath(t *testing.T) {
	for name, want := range map[string]string{
		"a":         "1/a",
		"ab":        "2/ab",
		"abc":       "3/a/abc",
		"taplo-cli": "ta/pl/taplo-cli",
		"Inflector": "in/fl/inflector",
	} {
		if got := IndexPath(name); got != want {
			t.Errorf("IndexPath(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestDownloadURL(t *testing.T) {
	const want = "https://static.crates.io/crates/taplo-cli/taplo-cli-0.10.0.crate"
	if got := DownloadURL("taplo-cli", "0.10.0"); got != want {
		t.Errorf("DownloadURL = %q, want %q", got, want)
	}
}

// IsSetter takes a crate page's bare setter, not a suffixed one or another host's.
func TestIsSetter(t *testing.T) {
	for setter, want := range map[string]bool{
		"https://crates.io/crates/taplo-cli":                   true,
		"https://crates.io/crates/taplo-cli?semver/minor":      false,
		"https://crates.io/crates/taplo-cli?name":              false,
		"https://index.crates.io/ta/pl/taplo-cli":              false,
		"https://github.com/tamasfe/taplo.git?ref/hash/string": false,
	} {
		if got := IsSetter(setter); got != want {
			t.Errorf("IsSetter(%q) = %v, want %v", setter, got, want)
		}
	}
}
