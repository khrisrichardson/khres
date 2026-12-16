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
		"https://www.npmjs.com/package/markdownlint-cli2":     pkgName,
		"https://www.npmjs.com/package/@scope/name":           "@scope/name",
		"https://www.npmjs.com/package/markdownlint-cli2/":    pkgName,
		"https://www.npmjs.com/markdownlint-cli2":             "",
		"https://registry.npmjs.org/package/markdownlint-cli": "",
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
		pkgName:        true,
		"@scope/name":  true,
		"lodash.merge": true,
		"Uppercase":    false,
		"@scope":       false,
		"@/name":       false,
		".hidden":      false,
		"with space":   false,
		"":             false,
	} {
		if got := ValidName(name); got != want {
			t.Errorf("ValidName(%q) = %v, want %v", name, got, want)
		}
	}
}

// TestLoadFunctionConfig loads Transformers the way the batch processor does: validated
// against the CRD schema, defaulted, then validated by Validate.
func TestLoadFunctionConfig(t *testing.T) {
	const header = "apiVersion: cli.npm.khres.dev/v1alpha1\nkind: Transformer\nmetadata:\n"

	tests := map[string]struct {
		doc     string
		wantErr string
	}{
		"package URL as the name": {
			doc: "  name: https://www.npmjs.com/package/markdownlint-cli2\n",
		},
		"scoped package": {
			doc: "  name: https://www.npmjs.com/package/@scope/name\n",
		},
		"name field": {
			doc: "  name: lint\nspec:\n  npmPackage: {name: markdownlint-cli2}\n",
		},
		"no package": {
			doc:     "  name: lint\n",
			wantErr: "spec.npmPackage.name",
		},
		"invalid name": {
			doc:     "  name: lint\nspec:\n  npmPackage: {name: Not-Valid}\n",
			wantErr: "not a valid npm package name",
		},
		"bad filter": {
			doc: "  name: lint\nspec:\n  npmPackage: {name: markdownlint-cli2}\n" +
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
