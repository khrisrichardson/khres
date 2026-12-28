// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform

import (
	"context"
	"testing"

	"github.com/khrisrichardson/khres/modules/coderabbitai/coderabbit/api"
	"github.com/khrisrichardson/khres/modules/coderabbitai/coderabbit/api/v1alpha1"
	"github.com/khrisrichardson/khres/modules/coderabbitai/coderabbit/internal/provider"
	ktransform "github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/transform"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/transform/transformtest"
)

// fakeLister returns fixed releases, each with the same digest.
type fakeLister []string

func (f fakeLister) List(context.Context, *v1alpha1.Release) ([]*provider.Metadata, error) {
	out := make([]*provider.Metadata, 0, len(f))
	for _, tag := range f {
		out = append(out, &provider.Metadata{Tag: tag, Digest: "sha256:0"})
	}

	return out, nil
}

func TestConformance(t *testing.T) {
	transformtest.API(t, api.TransformerCRD, v1alpha1.NewVirtualTransformer, cli)
	transformtest.Kind(t, transformtest.Source{
		Source: "release",
		Serve: func(_ *testing.T, versions ...string) (*ktransform.Kind, string) {
			return NewKind(WithLister(fakeLister(versions))), cli
		},
		Versions: []string{"1.0.0", "1.1.0"},
	})
}
