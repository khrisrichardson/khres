// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform

import (
	"testing"

	"github.com/khrisrichardson/khres/toolchains/alpinelinux/apk-tools/api/v1alpha1"
	ktransform "github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/transform"
	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/transform/transformtest"
)

func TestConformance(t *testing.T) {
	transformtest.API(t, v1alpha1.NewVirtualTransformer,
		"https://packages.wolfi.dev/os?name=git",
		"https://packages.wolfi.dev/os?name=git&arch=aarch64",
		"https://dl-cdn.alpinelinux.org/alpine?branch=v3.23&repo=main&name=git",
	)
	transformtest.Kind(t, transformtest.Source{
		Spec: transformtest.Spec{Source: "apkRepository"},
		Serve: func(_ *testing.T, versions ...string) (*ktransform.Kind, string) {
			return NewKind(WithLister(fakeLister(versions))), "https://packages.wolfi.dev/os?name=git"
		},
		Versions: []string{"2.50.0-r0", "2.51.0-r0"},
	})
}
