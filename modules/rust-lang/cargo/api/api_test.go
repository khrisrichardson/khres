// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package api_test

import (
	"strings"
	"testing"

	"sigs.k8s.io/kustomize/kyaml/yaml"

	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm"
	"github.com/khrisrichardson/khres/modules/rust-lang/cargo/api"
	"github.com/khrisrichardson/khres/modules/rust-lang/cargo/api/v1alpha1"
)

// TestLoad loads Transformers the way the batch processor does: checked against the CRD,
// defaulted, then validated by Validate.
func TestLoad(t *testing.T) {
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
			tr := &v1alpha1.Transformer{}

			err := krm.Load(yaml.MustParse(header+tt.doc), api.TransformerCRD, tr)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("Load() error = %v", err)
				}

				return
			}

			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("Load() error = %v, want one about %s", err, tt.wantErr)
			}
		})
	}
}
