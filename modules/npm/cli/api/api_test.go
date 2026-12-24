// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package api_test

import (
	"strings"
	"testing"

	"sigs.k8s.io/kustomize/kyaml/yaml"

	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm"
	"github.com/khrisrichardson/khres/modules/npm/cli/api"
	"github.com/khrisrichardson/khres/modules/npm/cli/api/v1alpha1"
)

// TestLoad loads Transformers the way the batch processor does: checked against the CRD,
// defaulted, then validated by Validate.
func TestLoad(t *testing.T) {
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
