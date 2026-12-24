// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package api_test

import (
	"strings"
	"testing"

	"sigs.k8s.io/kustomize/kyaml/yaml"

	"github.com/khrisrichardson/khres/modules/google/go-containerregistry/api"
	"github.com/khrisrichardson/khres/modules/google/go-containerregistry/api/v1alpha1"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm"
)

// TestLoad loads Transformers the way the batch processor does: checked against the CRD,
// defaulted, then validated by Validate.
func TestLoad(t *testing.T) {
	const image = "gcr.io/distroless/base"

	const header = "apiVersion: go-containerregistry.google.khres.dev/v1alpha1\n" +
		"kind: Transformer\nmetadata:\n"

	tests := map[string]struct {
		doc     string
		wantErr string
	}{
		"name only": {doc: "  name: " + image + "\n"},
		"targets without a gvk": {doc: "  name: n\nspec:\n  ociRepository:\n    name: " +
			image + "\n  targets:\n  - path: deploy.yaml\n"},
		"two filters": {
			doc:     "  name: n\nspec:\n  filter:\n    equals: {value: v1}\n    regexp: {expr: v}\n",
			wantErr: "only one of",
		},
		"bad constraints": {
			doc:     "  name: n\nspec:\n  policy:\n    semver: {constraints: '>>1'}\n",
			wantErr: "spec.policy.semver.constraints",
		},
		"wrong type": {doc: "  name: n\nspec:\n  ociRepository: not-a-map\n", wantErr: "ociRepository"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			tr := &v1alpha1.Transformer{}

			err := krm.Load(yaml.MustParse(header+tt.doc), api.TransformerCRD, tr)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("Load() error = %v", err)
				}

				if tr.Spec.OciRepository.Name == "" || tr.Spec.Policy.SemVer == nil {
					t.Errorf("not defaulted: %+v", tr.Spec)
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

	for _, field := range []string{"ociRepository", "gitRef", "filter", "policy"} {
		if _, ok := s.Properties["spec"].Properties[field]; !ok {
			t.Errorf("spec schema has no %q property", field)
		}
	}
}
