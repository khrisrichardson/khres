// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package policy

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/version"
)

func TestNumerical_Apply(t *testing.T) {
	nameFn := func(s string) string { return s }

	tests := []struct {
		name    string
		order   string
		tags    []string
		want    string
		wantErr bool
	}{
		{
			name:  "Higher number wins (DESC)",
			order: version.OrderDesc,
			tags:  []string{"2", numV10, numV15},
			want:  numV10,
		},
		{
			name:  "Lower number wins (ASC)",
			order: version.OrderAsc,
			tags:  []string{"2", numV10, numV15},
			want:  numV15,
		},
		{
			name:  "Non-numeric tag is skipped",
			order: version.OrderDesc,
			tags:  []string{numV10, "not-a-number"},
			want:  numV10,
		},
		{
			name:    "No numeric tag returns error",
			order:   version.OrderDesc,
			tags:    []string{"latest", "not-a-number"},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			n := &Numerical[string]{
				Numerical: &version.Numerical{Order: tt.order},
				NameFn:    nameFn,
			}

			got, latest, err := n.Apply(tt.tags, nil)

			if tt.wantErr {
				assert.Error(t, err)
			} else {
				require.NoError(t, err)
				assert.Equal(t, tt.want, got.Value)
				assert.Equal(t, got, latest, "Winner and Latest should be identical for Numerical")
			}
		})
	}
}

func TestNumerical_Apply_MismatchedDepth(t *testing.T) {
	nameFn := func(s string) string { return s }

	tests := []struct {
		name  string
		order string
		tags  []string
		want  string
	}{
		{
			name:  "Higher depth wins (DESC)",
			order: version.OrderDesc,
			tags:  []string{"1.2", "1.2.1", "1.1.9"},
			want:  "1.2.1",
		},
		{
			name:  "Shorter version wins if segments are higher (DESC)",
			order: version.OrderDesc,
			tags:  []string{"1.3", "1.2.9", "1.2.10"},
			want:  "1.3",
		},
		{
			name:  "Deeply nested numeric strings",
			order: version.OrderDesc,
			tags:  []string{"1.0.0.0.1", "1.0.0.0.2"},
			want:  "1.0.0.0.2",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			n := &Numerical[string]{
				Numerical: &version.Numerical{Order: tt.order},
				NameFn:    nameFn,
			}

			got, latest, err := n.Apply(tt.tags, nil)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got.Value)
			assert.Equal(t, got, latest)
		})
	}
}
