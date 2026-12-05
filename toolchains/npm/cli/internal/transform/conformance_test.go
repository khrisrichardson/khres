// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform

import (
	"testing"

	ktransform "github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/transform"
	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/transform/transformtest"
	"github.com/khrisrichardson/khres/toolchains/npm/cli/api/v1alpha1"
)

func TestConformance(t *testing.T) {
	transformtest.API(t, v1alpha1.NewVirtualTransformer,
		"https://www.npmjs.com/package/widget",
		"https://www.npmjs.com/package/@scope/widget",
	)
	transformtest.Kind(t, transformtest.Source{
		Spec: transformtest.Spec{Source: "npmPackage"},
		Serve: func(_ *testing.T, versions ...string) (*ktransform.Kind, string) {
			var latest string
			if len(versions) > 0 {
				latest = versions[len(versions)-1]
			}
			return NewKind(WithLister(fakeLister{versions, latest})),
				"https://www.npmjs.com/package/widget"
		},
		Versions: []string{"1.0.0", "1.1.0"},
	})
}
