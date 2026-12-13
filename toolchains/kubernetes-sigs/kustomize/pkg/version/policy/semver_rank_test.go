// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package policy

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/version"
)

// The winner must not depend on the order a registry or remote lists its tags in.
func TestSemVer_Apply_OrderIndependent(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		constraints string
		tags        []string
		want        string
	}{
		{
			name:        "constraint admitting pre-releases takes the highest",
			constraints: ">=1.2.0-0",
			tags:        []string{"v1.2.5", "v1.3.0-rc.1"},
			want:        "v1.3.0-rc.1",
		},
		{
			name:        "line alias and release tie: the more specific tag wins",
			constraints: "*",
			tags:        []string{"3.23", "3.23.0"},
			want:        "3.23.0",
		},
		{
			name:        "v-prefixed and bare tie: the greater name wins",
			constraints: "*",
			tags:        []string{tagV123, "1.2.3"},
			want:        tagV123,
		},
		{
			name:        "only pre-releases under *: the highest pre-release",
			constraints: "*",
			tags:        []string{"v0.1.0-alpha.9", "v0.1.0-alpha.33", "v0.1.0-alpha.10"},
			want:        "v0.1.0-alpha.33",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p := &SemVer[string]{
				SemVer: &version.SemVer{Constraints: tt.constraints},
				NameFn: func(s string) string { return s },
			}
			forward := slices.Clone(tt.tags)
			backward := slices.Clone(tt.tags)
			slices.Reverse(backward)

			for _, tags := range [][]string{forward, backward} {
				winner, _, err := p.Apply(tags, nil)
				require.NoError(t, err)
				require.NotNil(t, winner, "tags %v", tags)
				assert.Equal(t, tt.want, winner.Value, "tags %v", tags)
			}
		})
	}
}

func TestComponents(t *testing.T) {
	t.Parallel()

	for name, want := range map[string]int{
		"v1.20.2-alpine": 3,
		"6.65":           2,
		"26-jdk":         1,
		"latest":         0,
	} {
		assert.Equal(t, want, components(name), name)
	}
}
