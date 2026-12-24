// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package api_test

import (
	"strings"
	"testing"

	"sigs.k8s.io/kustomize/kyaml/yaml"

	"github.com/khrisrichardson/khres/modules/git/git/api"
	"github.com/khrisrichardson/khres/modules/git/git/api/v1alpha1"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm"
)

// TestLoad loads Transformers the way the batch processor does: checked against the CRD,
// defaulted, then validated by Validate.
func TestLoad(t *testing.T) {
	const header = "apiVersion: git.git.khres.dev/v1alpha1\nkind: Transformer\nmetadata:\n"

	tests := []struct {
		name    string
		doc     string
		wantErr string
	}{
		{name: "name only", doc: "  name: https://example.invalid/org/repo.git\n"},
		{name: "pinned ref without a type", doc: `  name: n
spec:
  gitRepository:
    url: https://example.invalid/org/repo.git
    ref:
      name: main
  targets:
  - path: cm.yaml
`},
		{name: "unknown ref type", wantErr: "type", doc: `  name: n
spec:
  gitRepository:
    url: https://example.invalid/org/repo.git
    ref:
      type: note
`},
		{name: "no URL", wantErr: "spec.gitRepository.url", doc: "  name: not-a-url\n"},
		{name: "two policies", wantErr: "only one of", doc: `  name: https://example.invalid/org/repo.git
spec:
  policy:
    semver: {}
    alphabetical: {}
`},
		{name: "invalid filter", wantErr: "spec.filter.regexp.expr", doc: `  name: n
spec:
  gitRepository:
    url: https://example.invalid/org/repo.git
  filter:
    regexp:
      expr: "("
`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tr := &v1alpha1.Transformer{}

			err := krm.Load(yaml.MustParse(header+tt.doc), api.TransformerCRD, tr)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("Load() error = %v", err)
				}

				if tr.Spec.GitRepository.Ref.Type != "tag" {
					t.Errorf("not defaulted: %+v", tr.Spec.GitRepository)
				}

				return
			}

			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("Load() error = %v, want one about %s", err, tt.wantErr)
			}
		})
	}
}

func TestSchema(t *testing.T) {
	s, err := krm.Schema(krm.GVK{
		Group: v1alpha1.Group, Version: v1alpha1.Version, Kind: v1alpha1.KindTransformer,
	}, api.TransformerCRD)
	if err != nil {
		t.Fatalf("Schema() error = %v", err)
	}

	for _, field := range []string{"gitRepository", "filter", "policy", "paths", "targets"} {
		if _, ok := s.Properties["spec"].Properties[field]; !ok {
			t.Errorf("spec schema has no %q property", field)
		}
	}
}
