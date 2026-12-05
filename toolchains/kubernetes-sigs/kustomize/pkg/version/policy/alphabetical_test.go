// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package policy

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/version"
)

func TestAlphabetical_Apply_DESC(t *testing.T) {
	candidates := []string{"apple", "zebra", "mango"}
	nameFn := func(s string) string { return s }

	a := &Alphabetical[string]{
		Alphabetical: &version.Alphabetical{
			Order: version.OrderDesc,
		},
		NameFn: nameFn,
	}

	got, latest, err := a.Apply(candidates, nil)

	require.NoError(t, err)
	assert.Equal(t, "zebra", got.Value)
	assert.Equal(t, got, latest, "Winner and Latest should be identical for Alphabetical")
}

func TestAlphabetical_Apply_ASC(t *testing.T) {
	candidates := []string{"apple", "zebra", "mango"}
	nameFn := func(s string) string { return s }

	a := &Alphabetical[string]{
		Alphabetical: &version.Alphabetical{
			Order: version.OrderAsc,
		},
		NameFn: nameFn,
	}

	got, latest, err := a.Apply(candidates, nil)

	require.NoError(t, err)
	assert.Equal(t, "apple", got.Value)
	assert.Equal(t, got, latest)
}

func TestAlphabetical_Apply_Empty_Error(t *testing.T) {
	a := &Alphabetical[string]{
		Alphabetical: &version.Alphabetical{Order: version.OrderDesc},
		NameFn:       func(s string) string { return s },
	}
	_, _, err := a.Apply(nil, nil)
	require.Error(t, err)
}

func TestAlphabetical_Apply_SemVerParsed(t *testing.T) {
	candidates := []string{tagV100, "v2.0.0"}
	nameFn := func(s string) string { return s }

	a := &Alphabetical[string]{
		Alphabetical: &version.Alphabetical{
			Order: version.OrderDesc,
		},
		NameFn: nameFn,
	}

	got, _, err := a.Apply(candidates, nil)
	require.NoError(t, err)
	assert.Equal(t, "v2.0.0", got.Value)
	assert.NotNil(t, got.SemVer, "SemVer should be parsed for a valid semver tag")
}

func TestAlphabetical_Apply_NonSemVerTag(t *testing.T) {
	candidates := []string{"stable", "nightly"}
	nameFn := func(s string) string { return s }

	a := &Alphabetical[string]{
		Alphabetical: &version.Alphabetical{
			Order: version.OrderDesc,
		},
		NameFn: nameFn,
	}

	got, _, err := a.Apply(candidates, nil)
	require.NoError(t, err)
	assert.Equal(t, "stable", got.Value)
	assert.Nil(t, got.SemVer, "SemVer should be nil for non-semver tags")
}

func TestPolicy_New(t *testing.T) {
	nameFn := func(s string) string { return s }

	t.Run("SemVer", func(t *testing.T) {
		p := &version.Policy{SemVer: &version.SemVer{Constraints: "*"}}
		assert.NotNil(t, New[string](p, nameFn))
	})

	t.Run("Numerical", func(t *testing.T) {
		p := &version.Policy{Numerical: &version.Numerical{Order: version.OrderDesc}}
		assert.NotNil(t, New[string](p, nameFn))
	})

	t.Run("Alphabetical", func(t *testing.T) {
		p := &version.Policy{Alphabetical: &version.Alphabetical{Order: version.OrderDesc}}
		assert.NotNil(t, New[string](p, nameFn))
	})

	t.Run("Nil when empty", func(t *testing.T) {
		assert.Nil(t, New[string](&version.Policy{}, nameFn))
	})
}
