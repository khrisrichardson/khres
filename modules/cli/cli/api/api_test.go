// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package api_test

import (
	"strings"
	"testing"

	"sigs.k8s.io/kustomize/kyaml/yaml"

	"github.com/khrisrichardson/khres/modules/cli/cli/api"
	"github.com/khrisrichardson/khres/modules/cli/cli/api/v1alpha1"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm"
)

// TestLoad loads Transformers the way the batch processor does: checked against the CRD,
// defaulted, then validated by Validate.
func TestLoad(t *testing.T) {
	const tool = "https://github.com/example/tool/releases/latest/download/tool-linux-amd64"

	const header = "apiVersion: cli.cli.khres.dev/v1alpha1\nkind: Transformer\nmetadata:\n"

	tests := map[string]struct {
		doc     string
		wantErr string
	}{
		"release URL as the name": {doc: "  name: " + tool + "\n"},
		"fields": {
			doc: "  name: tool\nspec:\n  githubRelease:\n" +
				"    {owner: example, repo: tool, asset: tool-linux-amd64}\n",
		},
		"no release": {doc: "  name: tool\n", wantErr: "spec.githubRelease.owner"},
		"bad asset": {
			doc: "  name: tool\nspec:\n  githubRelease:\n" +
				"    {owner: example, repo: tool, asset: 'a/b'}\n",
			wantErr: "spec.githubRelease.asset",
		},
		"bad filter": {
			doc:     "  name: " + tool + "\nspec:\n  filter:\n    regexp: {expr: '('}\n",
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
