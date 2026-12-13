// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform

import (
	"testing"

	"github.com/khrisrichardson/khres/toolchains/coderabbitai/coderabbit/api/v1alpha1"
	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/krm"
	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/version"
)

// The newest release, the one candidate, wins; a policy that refuses it leaves
// none, and the run fails rather than keep a pin it can no longer read the
// releases of.
func TestCollectData(t *testing.T) {
	tr := v1alpha1.NewVirtualTransformer(cli)

	e := New(tr, krm.NewIndex(nil), fakeLister{newest})
	if err := e.CollectData(t.Context()); err != nil {
		t.Fatal(err)
	}

	if r := e.Base.Status.Resolved; r == nil || r.Value != newest {
		t.Errorf("resolved %v, want %s", r, newest)
	}

	refused := v1alpha1.NewVirtualTransformer(cli)
	refused.Spec.Policy = &version.Policy{SemVer: &version.SemVer{Constraints: "< 0.9.0"}}

	e = New(refused, krm.NewIndex(nil), fakeLister{newest})
	if err := e.CollectData(t.Context()); err == nil {
		t.Errorf("CollectData refusing the newest release = nil, want an error; resolved %v",
			e.Base.Status.Resolved)
	}
}
