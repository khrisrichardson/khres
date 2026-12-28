// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"path"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/cli/cli/api/v1alpha1"
	"github.com/khrisrichardson/khres/modules/cli/cli/internal/provider"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm"
	ktransform "github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/transform"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/version"
)

func TestPickWinner(t *testing.T) {
	rel := func(tag string, pre bool) *provider.Metadata {
		return &provider.Metadata{Tag: tag, Prerelease: pre}
	}

	type releases = []*provider.Metadata

	tests := []struct {
		name           string
		in             releases
		winner, newest string
	}{
		{
			"stable over newer beta",
			releases{rel(beta, true), rel(stable, false), rel(older, false)},
			stable, beta,
		},
		{
			"marked pre-release is not stable",
			releases{rel("v2.0.0", true), rel(v100, false)},
			v100, "v2.0.0",
		},
		{
			"only pre-releases",
			releases{rel(v100+"-rc.1", true), rel(v100+"-rc.2", true)},
			v100 + "-rc.2", v100 + "-rc.2",
		},
		{
			"non-SemVer tags ignored",
			releases{rel("latest", false), rel(v100, false)},
			v100, v100,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			winner, newest, ok := pickWinner(tt.in)
			if !ok || winner == nil || winner.Tag != tt.winner ||
				newest == nil || newest.Tag != tt.newest {
				t.Errorf("pickWinner = %v, %v, %v; want %s, %s",
					winner, newest, ok, tt.winner, tt.newest)
			}
		})
	}

	if winner, _, ok := pickWinner(releases{rel("latest", false)}); ok || winner != nil {
		t.Errorf("pickWinner with no SemVer tag = %v, %v; want nil, false", winner, ok)
	}
}

// fakeLister returns fixed releases, each with the same digest.
type fakeLister []string

func (f fakeLister) List(
	_ context.Context, r *v1alpha1.GitHubRelease,
) ([]*provider.Metadata, error) {
	out := make([]*provider.Metadata, 0, len(f))
	for _, tag := range f {
		out = append(out, &provider.Metadata{Tag: tag, Asset: r.Asset, Digest: "sha256:0"})
	}

	return out, nil
}

// reply answers every request with its body.
type reply string

func (r reply) RoundTrip(req *http.Request) (*http.Response, error) {
	return &http.Response{
		StatusCode: http.StatusOK, Status: "200 OK", Header: http.Header{},
		Body: io.NopCloser(strings.NewReader(string(r))), Request: req,
	}, nil
}

// A release's own notes are no evidence that it fixes a vulnerability: one that says
// it does waits as any other.
func TestReleaseNotesSkipNoWait(t *testing.T) {
	t.Setenv(ktransform.ReleasedBeforeEnv, "2026-12-09T00:00:00Z")

	digest := "sha256:" + strings.Repeat("a", 64)
	release := func(tag, published, notes string) string {
		return fmt.Sprintf(`{"tag_name":%q,"published_at":%q,"body":%q,"assets":[{"name":%q,`+
			`"digest":%q}]}`, tag, published, notes, path.Base(tool), digest)
	}
	lister := &provider.GitHub{Client: &http.Client{Transport: reply("[" +
		release(stable, "2026-12-10T00:00:00Z", "Security: fixes CVE-2026-0001 in "+older) + "," +
		release(older, "2026-11-01T00:00:00Z", "") + "]")}}

	e := New(v1alpha1.NewVirtualTransformer(tool), krm.NewIndex(nil), lister)
	if err := e.CollectData(context.Background()); err != nil {
		t.Fatal(err)
	}

	if got := e.Base.Status.Resolved.Value; got != older {
		t.Errorf("moved to %s, want %s", got, older)
	}
}

func TestCollectData(t *testing.T) {
	tests := map[string]struct {
		lister         fakeLister
		policy         *version.Policy
		winner, newest string
	}{
		"the highest stable release wins over a newer pre-release": {
			lister: fakeLister{older, stable, beta},
			winner: stable, newest: beta,
		},
		"a policy decides, and the newer release is still reported": {
			lister: fakeLister{older, stable},
			policy: &version.Policy{SemVer: &version.SemVer{Constraints: "< 1.14.7"}},
			winner: older, newest: stable,
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			tr := v1alpha1.NewVirtualTransformer(tool)
			tr.Spec.Policy = tt.policy

			e := New(tr, krm.NewIndex(nil), tt.lister)
			if err := e.CollectData(context.Background()); err != nil {
				t.Fatal(err)
			}

			var winner, newest string
			if r := e.Base.Status.Resolved; r != nil {
				winner = r.Value
			}

			if l := e.Base.Status.Latest; l != nil {
				newest = l.Value
			}

			if winner != tt.winner || newest != tt.newest {
				t.Errorf("winner, newest = %s, %s; want %s, %s", winner, newest, tt.winner, tt.newest)
			}
		})
	}
}
