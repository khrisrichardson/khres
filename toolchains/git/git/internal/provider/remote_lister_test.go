// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"slices"
	"strings"
	"testing"

	"github.com/go-git/go-git/v5/plumbing"
	"github.com/khrisrichardson/khres/toolchains/git/git/internal/providertest"
	"github.com/stretchr/testify/assert"
)

func TestList_Logic(t *testing.T) {
	mockRefs := []*plumbing.Reference{
		plumbing.NewReferenceFromStrings(refTagV100, "h1"),
		plumbing.NewReferenceFromStrings("refs/tags/v2.0.0", "h2"),
		plumbing.NewReferenceFromStrings("refs/heads/main", "h3"),
	}

	t.Run("FilterTags", func(t *testing.T) {
		tags := FilterTags(mockRefs)

		assert.Len(t, tags, 2)
		assert.Equal(t, "v1.0.0", tags[0].Name().Short())
	})

	t.Run("FilterBranches", func(t *testing.T) {
		branches := FilterBranches(mockRefs)

		assert.Len(t, branches, 1)
		assert.Equal(t, "main", branches[0].Name().Short())
	})

	t.Run("Sorting", func(t *testing.T) {
		tags := FilterTags(mockRefs)

		// Newest name first.
		slices.SortFunc(tags, func(a, b *plumbing.Reference) int {
			return strings.Compare(b.Name().Short(), a.Name().Short())
		})

		assert.Equal(t, "v2.0.0", tags[0].Name().Short())
	})
}

// Compile-time checks that the remote lister and the test double satisfy Lister.
var (
	_ Lister = (*RemoteLister)(nil)
	_ Lister = (*providertest.MockLister)(nil)
)
