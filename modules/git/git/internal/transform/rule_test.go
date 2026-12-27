// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/khrisrichardson/khres/modules/git/git/api/v1alpha1"
	"github.com/khrisrichardson/khres/modules/git/git/internal/providertest"
	ktransform "github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/transform"
)

// A rule's range and cutoff hold a repository's tags, plain or prefixed, and a rule
// that states neither leaves the newest tag the run's cutoff allows.
func TestFollow(t *testing.T) {
	const beforeOld = "2026-12-08T00:00:00Z"

	for name, c := range map[string]struct {
		prefix string
		rule   ktransform.UpdateRule
		want   string
		held   bool
	}{
		"nothing stated": {rule: ktransform.UpdateRule{}, want: tagV110},
		"any version":    {rule: ktransform.UpdateRule{AllowedVersions: "*"}, want: tagV110},
		"a range":        {rule: ktransform.UpdateRule{AllowedVersions: "< 1.1.0"}, want: tagV100},
		"a range, prefixed": {
			prefix: "chart-", rule: ktransform.UpdateRule{AllowedVersions: "< 1.1.0"}, want: "1.0.0",
		},
		"a cutoff": {rule: ktransform.UpdateRule{ReleasedBefore: beforeOld}, held: true},
	} {
		t.Run(name, func(t *testing.T) {
			tag := func(v string) string {
				if c.prefix != "" {
					return c.prefix + v[1:]
				}

				return v
			}
			d := &fakeDater{released: map[string]time.Time{tag(tagV110): old, tag(tagV100): old}}
			e := floorEngine(t, v1alpha1.NewVirtualTransformer("https://"+invalidHost+"/a.git"), d,
				providertest.NewRef("refs/tags/"+tag(tagV110), hashYoung),
				providertest.NewRef("refs/tags/"+tag(tagV100), hashOld))

			require.NoError(t, e.Follow(&c.rule))
			require.NoError(t, e.CollectData(context.Background()))
			assert.Equal(t, c.held, e.Base.Status.Held)

			if !c.held {
				assert.Equal(t, c.want, e.Base.Status.Resolved.Value)
			}
		})
	}
}
