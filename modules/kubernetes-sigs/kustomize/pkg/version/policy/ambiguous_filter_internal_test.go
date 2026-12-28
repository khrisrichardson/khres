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

func TestPolicy_AmbiguousFilterHandling(t *testing.T) {
	t.Parallel()

	// Generic candidates using strings
	candidates := []string{tagV120, tagV121RC}
	nameFn := func(s string) string { return s }

	const semverExpr = `^v?(?P<major>0|[1-9]\d*)(?:\.(?P<minor>0|[1-9]\d*))?` +
		`(?:\.(?P<patch>0|[1-9]\d*))?` +
		`(?:-(?P<prerelease>(?:0|[1-9]\d*|\d*[a-zA-Z-][0-9a-zA-Z-]*)` +
		`(?:\.(?:0|[1-9]\d*|\d*[a-zA-Z-][0-9a-zA-Z-]*))*))?` +
		`(?:\+(?P<buildmetadata>[0-9a-zA-Z-]+(?:\.[0-9a-zA-Z-]+)*))?$`

	re := regexp.MustCompile(semverExpr)

	tests := []struct {
		name        string
		constraints string
		wantWinner  string
		wantLatest  string
	}{
		{
			name:        "Stable wins over RC within same major/minor",
			constraints: "^1.2.0",
			wantWinner:  tagV120,
			wantLatest:  tagV121RC,
		},
		{
			name:        "RC wins if explicitly allowed by constraint",
			constraints: ">=1.2.1-rc.1",
			wantWinner:  tagV121RC,
			wantLatest:  tagV121RC,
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
			got, latest, err := s.Apply(candidates, re)

			require.NoError(t, err)
			assert.Equal(t, tt.wantWinner, got.Value)
			assert.Equal(t, tt.wantLatest, latest.Value,
				"Latest should be correctly identified regardless of constraints")
		})
	}
}
