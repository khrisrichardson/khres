// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform_test

import (
	"testing"

	"github.com/khrisrichardson/khres/modules/git/git/api"
	"github.com/khrisrichardson/khres/modules/git/git/api/v1alpha1"
	"github.com/khrisrichardson/khres/modules/git/git/internal/gittest"
	"github.com/khrisrichardson/khres/modules/git/git/internal/transform"
	ktransform "github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/transform"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/transform/transformtest"
)

// The source is a local repository with a commit tagged with each version, which
// only an explicit Transformer names: a setter reads no file:// URL.
func TestConformance(t *testing.T) {
	transformtest.API(t, api.TransformerCRD, v1alpha1.NewVirtualTransformer,
		"https://github.com/example/widget.git",
		"https://gitlab.com/example/widget.git",
	)
	transformtest.Kind(t, transformtest.Source{
		Source: "gitRepository",
		Serve: func(t *testing.T, versions ...string) (*ktransform.Kind, string) {
			t.Helper()

			r := gittest.New(t)
			for _, v := range versions {
				r.AnnotatedTag(v, r.Commit(v))
			}

			if len(versions) == 0 {
				r.Commit("untagged")
			}

			return transform.NewKind(transform.WithHosts(nil)), r.URL()
		},
		Versions: []string{"v1.0.0", "v1.1.0"},
	})
}
