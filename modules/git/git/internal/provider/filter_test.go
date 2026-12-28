// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package provider_test

import (
	"testing"

	"github.com/go-git/go-git/v5/plumbing"

	"github.com/khrisrichardson/khres/modules/git/git/internal/provider"
)

func TestPeelTags(t *testing.T) {
	tagObject := plumbing.NewHash("1111111111111111111111111111111111111111")
	commit := plumbing.NewHash("2222222222222222222222222222222222222222")
	light := plumbing.NewHash("3333333333333333333333333333333333333333")

	got := provider.PeelTags([]*plumbing.Reference{
		plumbing.NewHashReference(refTagV100, tagObject),
		plumbing.NewHashReference(refTagV100+"^{}", commit),
		plumbing.NewHashReference("refs/tags/v0.9.0", light),
	})

	want := map[string]plumbing.Hash{
		refTagV100:         commit, // annotated: its commit, not the tag object
		"refs/tags/v0.9.0": light,  // lightweight: unchanged
	}
	if len(got) != len(want) {
		t.Fatalf("got %d references, want %d: %v", len(got), len(want), got)
	}

	for _, rf := range got {
		if hash, ok := want[rf.Name().String()]; !ok || rf.Hash() != hash {
			t.Errorf("%s = %s, want %s", rf.Name(), rf.Hash(), hash)
		}
	}
}

func TestGitMetadataTargetOfHashReference(t *testing.T) {
	commit := plumbing.NewHash("2222222222222222222222222222222222222222")
	md := provider.GitMetadata{Ref: plumbing.NewHashReference(refTagV100, commit)}.GetMetadata()

	if got := md["?ref/target/string"]; got != commit.String() {
		t.Errorf("?ref/target/string = %q, want %q", got, commit.String())
	}

	if got := md["?ref/target/short"]; got != "2222222" {
		t.Errorf("?ref/target/short = %q, want 2222222", got)
	}
}
