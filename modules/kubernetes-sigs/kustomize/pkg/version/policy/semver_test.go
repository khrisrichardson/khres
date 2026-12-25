// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package policy

import (
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/version"
)

func TestSemVer_Apply_EdgeCases(t *testing.T) {
	t.Parallel()

	// Generic NameFn for string testing
	nameFn := func(s string) string { return s }

	tests := []struct {
		name        string
		constraints string
		tags        []string
		wantWinner  string
		wantLatest  string
	}{
		{
			name:        "Mixed v-prefix and non-v",
			constraints: "*",
			tags:        []string{"1.1.0", tagV100, tagV120},
			wantWinner:  tagV120,
			wantLatest:  tagV120,
		},
		{
			name:        "Pre-release vs Stable",
			constraints: "*",
			tags:        []string{"v1.0.0-rc.1", tagV100},
			wantWinner:  tagV100,
			wantLatest:  tagV100,
		},
		{
			name:        "Constraint pinning to minor",
			constraints: "~1.1.0",
			tags:        []string{"v1.0.9", "v1.1.5", tagV120},
			wantWinner:  "v1.1.5",
			wantLatest:  tagV120, // Absolute highest stable wins latest
		},
		{
			name:        "Build metadata: first match in descending-sorted list wins",
			constraints: "1.0.0",
			tags:        []string{tagV100Build, "v1.0.0+build.1"},
			wantWinner:  tagV100Build,
			wantLatest:  tagV100Build,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s := &SemVer[string]{
				SemVer: &version.SemVer{
					Constraints: tt.constraints,
				},
				NameFn: nameFn,
			}

			// Capture winner and latest from generic candidates
			got, latest, err := s.Apply(tt.tags, nil)

			require.NoError(t, err)
			assert.Equal(t, tt.wantWinner, got.Value, "Winner mismatch")
			assert.Equal(t, tt.wantLatest, latest.Value, "Latest mismatch")
		})
	}
}

func TestFormatVersion(t *testing.T) {
	tests := []struct {
		name     string
		val      string
		expr     string
		template string
		want     string
	}{
		{
			name:     "Standard v-prefix (Default Mapping)",
			val:      tagV123,
			expr:     `^v?(?P<major>\d+)\.(?P<minor>\d+)\.(?P<patch>\d+)$`,
			template: "",
			want:     numV123,
		},
		{
			name:     "Custom Template Mapping (Named Captures)",
			val:      "release-2024-v1-2-3",
			expr:     `release-(?P<year>\d+)-v(?P<v1>\d+)-(?P<v2>\d+)-(?P<v3>\d+)`,
			template: "{{.v1}}.{{.v2}}.{{.v3}}",
			want:     numV123,
		},
		{
			name: "Complex prefix with build metadata (Default Mapping)",
			val:  "myapp-v2.0.1-beta+2023",
			expr: `myapp-v(?P<major>\d+)\.(?P<minor>\d+)\.(?P<patch>\d+)` +
				`-(?P<prerelease>[^+]+)\+(?P<buildmetadata>.+)`,
			want: "2.0.1-beta+2023",
		},
		{
			name:     "Partial Template with Static Text",
			val:      "v2-stable",
			expr:     `v(?P<major>\d+)-(?P<env>\w+)`,
			template: "{{.major}}.0.0-{{.env}}",
			want:     "2.0.0-stable",
		},
		{
			name:     "Template with spaces inside actions",
			val:      tagV123,
			expr:     `^v(?P<major>\d+)\.(?P<minor>\d+)\.(?P<patch>\d+)$`,
			template: "{{ .major }}.{{ .minor }}.{{ .patch }}",
			want:     numV123,
		},
		{
			name:     "Template naming a missing group returns original",
			val:      tagV123,
			expr:     `^v(?P<major>\d+)\.(?P<minor>\d+)\.(?P<patch>\d+)$`,
			template: "{{.major}}.{{.build}}",
			want:     tagV123,
		},
		{
			name: "No regex provided returns original",
			val:  numV123,
			expr: "",
			want: numV123,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var re *regexp.Regexp
			if tt.expr != "" {
				re = regexp.MustCompile(tt.expr)
			}

			assert.Equal(t, tt.want, FormatVersion(tt.val, re, tt.template))
		})
	}
}
