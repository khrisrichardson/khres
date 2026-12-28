// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform_test

import (
	"context"
	"testing"

	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/version"
	"github.com/khrisrichardson/khres/modules/npm/cli/api/v1alpha1"
	"github.com/khrisrichardson/khres/modules/npm/cli/internal/provider"
	"github.com/khrisrichardson/khres/modules/npm/cli/internal/transform"
)

// fakeLister returns fixed versions, latest naming the latest dist-tag.
type fakeLister struct {
	versions []string
	latest   string
}

func (f fakeLister) List(_ context.Context, p *v1alpha1.NpmPackage) ([]*provider.Metadata, error) {
	out := make([]*provider.Metadata, 0, len(f.versions))
	for _, v := range f.versions {
		out = append(out, &provider.Metadata{Name: p.Name, Version: v, Latest: v == f.latest})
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
	const url = "https://www.npmjs.com/package/markdownlint-cli2"

	tests := map[string]struct {
		lister fakeLister
		policy *version.Policy
		winner string
		newest string
	}{
		"the latest dist-tag wins over a newer untagged release": {
			lister: fakeLister{[]string{"1.9.0", v1100, v200, "2.1.0-beta.1"}, v1100},
			winner: v1100, newest: "2.1.0-beta.1",
		},
		"without a latest tag the highest stable release wins": {
			lister: fakeLister{[]string{"1.9.0", v1100, "2.0.0-rc.1"}, ""},
			winner: v1100, newest: "2.0.0-rc.1",
		},
		"with only pre-releases the newest wins": {
			lister: fakeLister{[]string{"0.1.0-alpha.1", alpha2}, ""},
			winner: alpha2, newest: alpha2,
		},
		"a policy overrides the dist-tag": {
			lister: fakeLister{[]string{v1100, v200}, v1100},
			policy: &version.Policy{SemVer: &version.SemVer{Constraints: "*"}},
			winner: v200, newest: v200,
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

// The kind's engines list versions with the lister WithLister gives.
func TestKindListsWithLister(t *testing.T) {
	e, _, err := transform.NewKind(
		transform.WithLister(fakeLister{[]string{v1100}, v1100}),
	).Discovered(
		"https://www.npmjs.com/package/markdownlint-cli2", krm.NewIndex(nil))
	if err != nil {
		t.Fatal(err)
	}

	if err := e.CollectData(context.Background()); err != nil {
		t.Fatalf("CollectData: %v", err)
	}
}
