// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform_test

import (
	"testing"

	ktransform "github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/transform"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/transform/transformtest"
	"github.com/khrisrichardson/khres/modules/rust-lang/cargo/api"
	"github.com/khrisrichardson/khres/modules/rust-lang/cargo/api/v1alpha1"
	"github.com/khrisrichardson/khres/modules/rust-lang/cargo/internal/transform"
)

func TestConformance(t *testing.T) {
	transformtest.API(t, api.TransformerCRD, v1alpha1.NewVirtualTransformer,
		"https://crates.io/crates/widget",
	)
	transformtest.Kind(t, transformtest.Source{
		Source: "crate",
		Serve: func(_ *testing.T, versions ...string) (*ktransform.Kind, string) {
			return transform.NewKind(
				transform.WithLister(fakeLister(versions)),
			), "https://crates.io/crates/widget"
		},
		Versions: []string{"1.0.0", "1.1.0"},
	})
}
