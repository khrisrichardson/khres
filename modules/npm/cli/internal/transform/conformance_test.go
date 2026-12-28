// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform_test

import (
	"testing"

	ktransform "github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/transform"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/transform/transformtest"
	"github.com/khrisrichardson/khres/modules/npm/cli/api"
	"github.com/khrisrichardson/khres/modules/npm/cli/api/v1alpha1"
	"github.com/khrisrichardson/khres/modules/npm/cli/internal/transform"
)

func TestConformance(t *testing.T) {
	transformtest.API(t, api.TransformerCRD, v1alpha1.NewVirtualTransformer,
		"https://www.npmjs.com/package/widget",
		"https://www.npmjs.com/package/@scope/widget",
	)
	transformtest.Kind(t, transformtest.Source{
		Source: "npmPackage",
		Serve: func(_ *testing.T, versions ...string) (*ktransform.Kind, string) {
			var latest string
			if len(versions) > 0 {
				latest = versions[len(versions)-1]
			}

			return transform.NewKind(transform.WithLister(fakeLister{versions, latest})),
				"https://www.npmjs.com/package/widget"
		},
		Versions: []string{"1.0.0", "1.1.0"},
	})
}
