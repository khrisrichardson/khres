// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package api_test

import (
	"testing"

	"github.com/khrisrichardson/khres/modules/coderabbitai/coderabbit/api"
	"github.com/khrisrichardson/khres/modules/coderabbitai/coderabbit/api/v1alpha1"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm"
)

func TestSchema(t *testing.T) {
	s, err := krm.Schema(krm.GVK{
		Group: v1alpha1.Group, Version: v1alpha1.Version, Kind: v1alpha1.KindTransformer,
	}, api.TransformerCRD)
	if err != nil {
		t.Fatalf("Schema() error = %v", err)
	}

	for _, field := range []string{"release", "filter", "policy", "targets", "paths"} {
		if _, ok := s.Properties["spec"].Properties[field]; !ok {
			t.Errorf("spec schema has no %q property", field)
		}
	}
}
