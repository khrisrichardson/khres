// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform_test

import (
	"testing"

	"github.com/khrisrichardson/khres/modules/alpinelinux/apk-tools/api/v1alpha1"
	"github.com/khrisrichardson/khres/modules/alpinelinux/apk-tools/internal/transform"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm"
	ktransform "github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/transform"
)

// A package takes the rule that it may move to any newer version, and refuses a range,
// which SemVer would read its build numbers wrong for.
func TestFollow(t *testing.T) {
	e := transform.New(v1alpha1.NewVirtualTransformer("https://"+v1alpha1.WolfiHost+"/os?name=git"),
		krm.NewIndex(nil), nil)

	if err := e.Follow(&ktransform.UpdateRule{AllowedVersions: "*"}); err != nil {
		t.Error(err)
	}

	if err := e.Follow(&ktransform.UpdateRule{AllowedVersions: "< 3.0.0"}); err == nil {
		t.Error("a range was taken")
	}
}
