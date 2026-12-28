// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform_test

import (
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/google/go-containerregistry/api"
	"github.com/khrisrichardson/khres/modules/google/go-containerregistry/api/v1alpha1"
	"github.com/khrisrichardson/khres/modules/google/go-containerregistry/internal/transform"
	ktransform "github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/transform"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/transform/transformtest"
)

func TestConformance(t *testing.T) {
	transformtest.API(t, api.TransformerCRD, v1alpha1.NewVirtualTransformer,
		"cgr.dev/chainguard/wolfi-base",
		"docker.io/library/postgres",
		"ghcr.io/siderolabs/talos",
	)
	transformtest.Kind(t, transformtest.Source{
		Source: "ociRepository", Field: "name",
		Serve: func(_ *testing.T, versions ...string) (*ktransform.Kind, string) {
			lister := &fakeLister{tags: versions, digest: "sha256:" + strings.Repeat("0", 64)}

			return transform.NewKind(transform.WithLister(lister)), "cgr.dev/chainguard/wolfi-base"
		},
		Versions: []string{"1.0.0", "1.1.0"},
	})
}
