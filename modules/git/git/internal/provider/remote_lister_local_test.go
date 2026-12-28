// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package provider_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/git/git/internal/gittest"

	"github.com/khrisrichardson/khres/modules/git/git/internal/providertest"

	"github.com/go-git/go-git/v5/plumbing"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/khrisrichardson/khres/modules/git/git/api/v1alpha1"
	"github.com/khrisrichardson/khres/modules/git/git/internal/provider"
)

func gitRepo(url, refType string) *v1alpha1.GitRepository {
	return &v1alpha1.GitRepository{URL: url, Ref: &v1alpha1.GitRef{Type: refType}}
}

func refNames(rfs []*plumbing.Reference) []string {
	names := make([]string, 0, len(rfs))
	for _, rf := range rfs {
		names = append(names, rf.Name().String())
	}

	return names
}

// TestRemoteLister_List_AnnotatedTagsResolveToCommits lists a real repository end to end and
// checks that every tag, annotated or lightweight, carries the hash of the commit it tags.
func TestRemoteLister_List_AnnotatedTagsResolveToCommits(t *testing.T) {
	r := gittest.New(t)
	c1 := r.Commit("one")
	c2 := r.Commit("two")

	tagObject100 := r.AnnotatedTag("v1.0.0", c1)
	r.LightweightTag("v1.1.0", c2)
	tagObject200 := r.AnnotatedTag("v2.0.0", c2)
	r.Branch("feature", c1)

	// Guard: the tag objects must differ from the commits, or the test proves nothing.
	require.NotEqual(t, c1, tagObject100)
	require.NotEqual(t, c2, tagObject200)

	l := &provider.RemoteLister{MaxRetries: 1}
	rfs, err := l.List(context.Background(), gitRepo(r.URL(), "tag"))
	require.NoError(t, err)

	// Newest name first; no peeled "^{}" entries and no branches.
	assert.Equal(t, []string{
		"refs/tags/v2.0.0",
		"refs/tags/v1.1.0",
		refTagV100,
	}, refNames(rfs))

	want := map[string]plumbing.Hash{
		"refs/tags/v2.0.0": c2, // annotated: the commit, not tagObject200
		"refs/tags/v1.1.0": c2, // lightweight
		refTagV100:         c1, // annotated: the commit, not tagObject100
	}
	for _, rf := range rfs {
		assert.Equal(t, want[rf.Name().String()], rf.Hash(), "hash of %s", rf.Name())
		assert.Equal(t, plumbing.HashReference, rf.Type())
	}

	md := provider.GitMetadata{Ref: rfs[0]}.GetMetadata()
	assert.Equal(t, c2.String(), md["?ref/hash/string"])
	assert.Equal(t, c2.String(), md["?ref/target/string"])
}

func TestRemoteLister_List_Branches(t *testing.T) {
	r := gittest.New(t)
	c1 := r.Commit("one")
	c2 := r.Commit("two")
	r.Branch("feature", c1)
	r.AnnotatedTag("v1.0.0", c2)

	l := &provider.RemoteLister{MaxRetries: 1}
	rfs, err := l.List(context.Background(), gitRepo(r.URL(), "branch"))
	require.NoError(t, err)

	// HEAD and tags are dropped; PlainInit's default branch is master.
	assert.Equal(t, []string{"refs/heads/master", "refs/heads/feature"}, refNames(rfs))
	assert.Equal(t, c2, rfs[0].Hash())
	assert.Equal(t, c1, rfs[1].Hash())
}

func TestRemoteLister_List_EmptyRepository(t *testing.T) {
	r := gittest.New(t)

	l := &provider.RemoteLister{MaxRetries: 1}
	_, err := l.List(context.Background(), gitRepo(r.URL(), "tag"))

	// go-git reports an empty remote as an error rather than an empty list.
	require.Error(t, err)
	assert.Contains(t, err.Error(), "git list failed for")
}

func TestRemoteLister_List_MissingRepository(t *testing.T) {
	gittest.Hermetic(t)
	missing := "file://" + filepath.Join(t.TempDir(), "absent")

	l := &provider.RemoteLister{MaxRetries: 1}
	rfs, err := l.List(context.Background(), gitRepo(missing, "tag"))

	require.Error(t, err)
	assert.Nil(t, rfs)
	assert.Contains(t, err.Error(), "git list failed for "+missing)
}

func TestRemoteLister_List_ErrorRedactsPassword(t *testing.T) {
	// A canceled context fails the request before any connection is attempted.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	l := &provider.RemoteLister{MaxRetries: 1}
	_, err := l.List(ctx, gitRepo("https://user:s3cr3t@example.invalid/org/repo.git", "tag"))

	require.Error(t, err)
	assert.NotContains(t, err.Error(), "s3cr3t")
	assert.Contains(t, err.Error(), "user:xxxxx@example.invalid")
}

func TestRemoteLister_Exists(t *testing.T) {
	r := gittest.New(t)
	r.LightweightTag("v1.0.0", r.Commit("one"))

	tests := []struct {
		name string
		url  string
		want bool
	}{
		{"existing repository", r.URL(), true},
		{"missing repository", "file://" + filepath.Join(t.TempDir(), "absent"), false},
		{"empty url", "", false},
	}

	l := &provider.RemoteLister{}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, l.Exists(context.Background(), tt.url))
		})
	}
}

func TestPeelTags_Table(t *testing.T) {
	tagObj := plumbing.NewHash(strings.Repeat("1", 40))
	commit := plumbing.NewHash(strings.Repeat("2", 40))
	other := plumbing.NewHash(strings.Repeat("3", 40))

	tests := []struct {
		name string
		in   []*plumbing.Reference
		want map[string]string // name -> hash, or "->target" for symbolic refs
	}{
		{
			name: "empty input",
			in:   nil,
			want: map[string]string{},
		},
		{
			name: "peeled entry listed before its tag",
			in: []*plumbing.Reference{
				plumbing.NewHashReference("refs/tags/v1^{}", commit),
				plumbing.NewHashReference("refs/tags/v1", tagObj),
			},
			want: map[string]string{"refs/tags/v1": commit.String()},
		},
		{
			name: "orphan peeled entry is dropped",
			in: []*plumbing.Reference{
				plumbing.NewHashReference("refs/tags/gone^{}", commit),
				plumbing.NewHashReference("refs/heads/main", other),
			},
			want: map[string]string{"refs/heads/main": other.String()},
		},
		{
			name: "symbolic reference is not rewritten",
			in: []*plumbing.Reference{
				plumbing.NewSymbolicReference("refs/tags/alias", "refs/tags/v1"),
				plumbing.NewHashReference("refs/tags/alias^{}", commit),
			},
			want: map[string]string{"refs/tags/alias": "->refs/tags/v1"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := provider.PeelTags(tt.in)
			require.NotNil(t, got)

			gotMap := map[string]string{}

			for _, rf := range got {
				if rf.Type() == plumbing.SymbolicReference {
					gotMap[rf.Name().String()] = "->" + rf.Target().String()

					continue
				}

				gotMap[rf.Name().String()] = rf.Hash().String()
			}

			assert.Equal(t, tt.want, gotMap)
		})
	}
}

func TestPeelTags_DoesNotMutateInput(t *testing.T) {
	tagObj := plumbing.NewHash(strings.Repeat("1", 40))
	commit := plumbing.NewHash(strings.Repeat("2", 40))
	tag := plumbing.NewHashReference("refs/tags/v1", tagObj)

	provider.PeelTags([]*plumbing.Reference{tag, plumbing.NewHashReference("refs/tags/v1^{}", commit)})

	assert.Equal(t, tagObj, tag.Hash())
}

func TestFilters_NilAndEmpty(t *testing.T) {
	assert.Empty(t, provider.FilterTags(nil))
	assert.Empty(t, provider.FilterBranches(nil))
	assert.Empty(t, provider.FilterTags([]*plumbing.Reference{
		plumbing.NewReferenceFromStrings("refs/heads/main", strings.Repeat("a", 40)),
	}))
	assert.Empty(t, provider.FilterBranches([]*plumbing.Reference{
		plumbing.NewReferenceFromStrings("refs/tags/v1", strings.Repeat("a", 40)),
	}))
}

func TestGitMetadata_GetMetadata(t *testing.T) {
	hash := strings.Repeat("ab", 20)

	t.Run("hash reference", func(t *testing.T) {
		md := provider.GitMetadata{Ref: providertest.NewRef("refs/heads/main", hash)}.GetMetadata()
		assert.Equal(t, map[string]string{
			"?ref/hash/short":    hash[:7],
			"?ref/hash/string":   hash,
			"?ref/name/short":    "main",
			"?ref/name/string":   "refs/heads/main",
			"?ref/target/short":  hash[:7],
			"?ref/target/string": hash,
		}, md)
	})

	t.Run("symbolic reference targets the named reference", func(t *testing.T) {
		ref := plumbing.NewSymbolicReference("HEAD", "refs/heads/main")
		md := provider.GitMetadata{Ref: ref}.GetMetadata()
		assert.Equal(t, "main", md["?ref/target/short"])
		assert.Equal(t, "refs/heads/main", md["?ref/target/string"])
		assert.Equal(t, "HEAD", md["?ref/name/string"])
	})
}
