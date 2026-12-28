// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform_test

import (
	"context"
	"testing"

	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/version"
	"github.com/khrisrichardson/khres/modules/rust-lang/cargo/api/v1alpha1"
	"github.com/khrisrichardson/khres/modules/rust-lang/cargo/internal/provider"
	"github.com/khrisrichardson/khres/modules/rust-lang/cargo/internal/transform"
)

// fakeLister returns fixed versions.
type fakeLister []string

func (f fakeLister) List(_ context.Context, c *v1alpha1.Crate) ([]*provider.Metadata, error) {
	out := make([]*provider.Metadata, 0, len(f))
	for _, v := range f {
		out = append(out, &provider.Metadata{Name: c.Name, Version: v})
	}

	return out, nil
}

func resolve(t *testing.T, tr *v1alpha1.Transformer, l fakeLister) (winner, latest string) {
	t.Helper()

	e := transform.New(tr, krm.NewIndex(nil), l)
	if err := e.CollectData(context.Background()); err != nil {
		t.Fatal(err)
	}

	if r := e.Base.Status.Resolved; r != nil {
		winner = r.Value
	}

	if l := e.Base.Status.Latest; l != nil {
		latest = l.Value
	}

	return winner, latest
}

func TestCollectData(t *testing.T) {
	const url = "https://crates.io/crates/taplo-cli"

	tests := map[string]struct {
		lister fakeLister
		policy *version.Policy
		winner string
		newest string
	}{
		"the highest stable release wins over a newer pre-release": {
			lister: fakeLister{v093, v0100, "0.11.0-rc.1"},
			winner: v0100, newest: "0.11.0-rc.1",
		},
		"versions compare as SemVer, not as text": {
			lister: fakeLister{v0100, v093},
			winner: v0100, newest: v0100,
		},
		"with only pre-releases the newest wins": {
			lister: fakeLister{"0.1.0-alpha.1", alpha2},
			winner: alpha2, newest: alpha2,
		},
		"a policy decides, and the newer version is still reported": {
			lister: fakeLister{v093, v0100},
			policy: &version.Policy{SemVer: &version.SemVer{Constraints: "< 0.10.0"}},
			winner: v093, newest: v0100,
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			tr := v1alpha1.NewVirtualTransformer(url)
			tr.Spec.Policy = tt.policy

			winner, newest := resolve(t, tr, tt.lister)
			if winner != tt.winner || newest != tt.newest {
				t.Errorf("winner, newest = %s, %s; want %s, %s", winner, newest, tt.winner, tt.newest)
			}
		})
	}
}
