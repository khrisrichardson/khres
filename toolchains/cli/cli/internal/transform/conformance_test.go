// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform

import (
	"testing"

	"github.com/khrisrichardson/khres/toolchains/cli/cli/api/v1alpha1"
	ktransform "github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/transform"
	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/transform/transformtest"
)

func TestConformance(t *testing.T) {
	transformtest.API(t, v1alpha1.NewVirtualTransformer,
		"https://github.com/example/tool/releases/latest/download/tool-linux-amd64",
		"https://github.com/example/tool/releases/latest/download/tool-*.linux.x86_64.tar.gz",
	)
	transformtest.Kind(t, transformtest.Source{
		Spec: transformtest.Spec{Source: "githubRelease"},
		Serve: func(_ *testing.T, versions ...string) (*ktransform.Kind, string) {
			return NewKind(WithLister(fakeLister(versions))),
				"https://github.com/example/tool/releases/latest/download/tool-linux-amd64"
		},
		Versions: []string{"v1.0.0", "v1.1.0"},
	})
}
