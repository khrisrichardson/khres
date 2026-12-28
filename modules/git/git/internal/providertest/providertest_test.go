// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package providertest_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/go-git/go-git/v5/plumbing"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/khrisrichardson/khres/modules/git/git/api/v1alpha1"
	"github.com/khrisrichardson/khres/modules/git/git/internal/providertest"
)

const refTagV100 = "refs/tags/v1.0.0"

func TestMockLister_List(t *testing.T) {
	g := &v1alpha1.GitRepository{URL: "https://example.invalid/org/repo.git"}
	refs := []*plumbing.Reference{providertest.NewRef(refTagV100, strings.Repeat("a", 40))}
	errBoom := errors.New("boom")

	t.Run("returns configured references", func(t *testing.T) {
		m := new(providertest.MockLister)
		m.On("List", mock.Anything, g).Return(refs, nil).Once()

		got, err := m.List(context.Background(), g)
		require.NoError(t, err)
		assert.Equal(t, refs, got)
		m.AssertExpectations(t)
	})

	t.Run("returns nil references with the configured error", func(t *testing.T) {
		m := new(providertest.MockLister)
		m.On("List", mock.Anything, g).Return(nil, errBoom).Once()

		got, err := m.List(context.Background(), g)
		require.ErrorIs(t, err, errBoom)
		assert.Nil(t, got)
	})

	t.Run("panics on a wrong return type", func(t *testing.T) {
		m := new(providertest.MockLister)
		m.On("List", mock.Anything, g).Return("not refs", nil).Once()

		assert.PanicsWithValue(t, "MockLister: unexpected return type string", func() {
			_, _ = m.List(context.Background(), g)
		})
	})
}

func TestNewRef(t *testing.T) {
	hash := strings.Repeat("c", 40)
	ref := providertest.NewRef("refs/tags/v1.2.3", hash)

	assert.Equal(t, plumbing.HashReference, ref.Type())
	assert.Equal(t, plumbing.ReferenceName("refs/tags/v1.2.3"), ref.Name())
	assert.Equal(t, hash, ref.Hash().String())
}
