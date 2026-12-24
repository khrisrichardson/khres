// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package api_test

import (
	"strings"
	"testing"

	"sigs.k8s.io/kustomize/kyaml/yaml"

	"github.com/khrisrichardson/khres/modules/alpinelinux/apk-tools/api"
	"github.com/khrisrichardson/khres/modules/alpinelinux/apk-tools/api/v1alpha1"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm"
)

// TestLoad loads Transformers the way the batch processor does: checked against the CRD,
// defaulted, then validated by Validate.
func TestLoad(t *testing.T) {
	const header = "apiVersion: apk-tools.alpinelinux.khres.dev/v1alpha1\n" +
		"kind: Transformer\nmetadata:\n"

	tests := map[string]struct {
		doc     string
		wantErr string
	}{
		"query URL as the name": {
			doc: "  name: https://dl-cdn.alpinelinux.org/alpine?branch=v3.23&repo=main&name=git\n",
		},
		"fields and targets": {doc: `  name: git
spec:
  apkRepository: {name: git, branch: v3.23, repo: main}
  targets:
  - gvk: {kind: ConfigMap}
`},
		"no package name": {
			doc:     "  name: https://dl-cdn.alpinelinux.org/alpine?branch=v3.23&repo=main\n",
			wantErr: "spec.apkRepository.name",
		},
		"branch without repo": {
			doc:     "  name: git\nspec:\n  apkRepository: {name: git, branch: v3.23}\n",
			wantErr: "needs a branch and a repo",
		},
		"Wolfi URL as the name": {
			doc: "  name: https://packages.wolfi.dev/os?name=git\n",
		},
		"Alpine without a branch": {
			doc:     "  name: git\nspec:\n  apkRepository: {name: git}\n",
			wantErr: "needs a branch and a repo",
		},
		"Wolfi with a branch": {
			doc: "  name: git\nspec:\n  apkRepository:\n" +
				"    {url: 'https://packages.wolfi.dev/os?name=git', branch: v3.23, repo: main}\n",
			wantErr: "Wolfi has one rolling repository",
		},
		"a policy": {
			doc: "  name: git\nspec:\n  apkRepository: {name: git, branch: v3.23, repo: main}\n" +
				"  policy:\n    semver: {constraints: '*'}\n",
			wantErr: "spec.policy: must be unset",
		},
		"bad filter": {
			doc: "  name: git\nspec:\n  apkRepository: {name: git}\n" +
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

				if tr.Spec.ApkRepository.Name != "git" || tr.Spec.ApkRepository.Arch != "x86_64" {
					t.Errorf("not defaulted: %+v", tr.Spec.ApkRepository)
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

	for _, field := range []string{"apkRepository", "gitRef", "filter", "policy", "targets", "paths"} {
		if _, ok := s.Properties["spec"].Properties[field]; !ok {
			t.Errorf("spec schema has no %q property", field)
		}
	}
}
