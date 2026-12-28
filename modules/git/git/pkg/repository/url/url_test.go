// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package url_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/khrisrichardson/khres/modules/git/git/pkg/repository/url"
)

func TestNormalizeURL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "empty", in: "", want: ""},
		{name: "whitespace only", in: "   \t\n", want: ""},
		{
			name: "trims surrounding whitespace",
			in:   "  https://github.com/org/repo  ",
			want: "https://github.com/org/repo",
		},
		{
			name: "dot git suffix kept",
			in:   "https://github.com/org/repo.git",
			want: "https://github.com/org/repo.git",
		},
		{
			name: "dot git followed by path is cut",
			in:   "https://example.com/org/repo.git/tree/main",
			want: urlExampleRepoGit,
		},
		{
			name: "dot git followed by query is cut",
			in:   "https://example.com/org/repo.git?ref=v1",
			want: urlExampleRepoGit,
		},
		{
			name: "dot git followed by trailing slash is cut",
			in:   "https://example.com/org/repo.git/",
			want: urlExampleRepoGit,
		},
		{
			name: "dot git inside a word is not cut",
			in:   "https://example.com/org/repo.github-pages",
			want: "https://example.com/org/repo.github-pages",
		},
		{
			name: "github extra path segments dropped",
			in:   "https://github.com/org/repo/tree/main/docs",
			want: "https://github.com/org/repo",
		},
		{
			name: "github scheme and host lowercased",
			in:   "HTTPS://GitHub.COM/Org/Repo/",
			want: "https://github.com/Org/Repo",
		},
		{
			name: "gitlab owner and repo kept",
			in:   "https://gitlab.com/group/project/-/tags",
			want: "https://gitlab.com/group/project",
		},
		{
			name: "github host only",
			in:   "https://github.com/",
			want: "https://github.com",
		},
		{
			name: "github owner only",
			in:   "https://github.com/org",
			want: "https://github.com",
		},
		{
			name: "other host keeps full path",
			in:   "https://Registry.Example.com/a/b/c/",
			want: "https://registry.example.com/a/b/c",
		},
		{
			name: "other host without path",
			in:   "https://registry.example.com/",
			want: "https://registry.example.com",
		},
		{
			name: "query string dropped for other hosts",
			in:   "https://example.com/a/b?x=1",
			want: "https://example.com/a/b",
		},
		{
			name: "no scheme trims trailing slash",
			in:   "example.com/org/repo/",
			want: "example.com/org/repo",
		},
		{
			name: "scp-like address cut after its repository",
			in:   "git@github.com:org/repo.git/charts/foo",
			want: "git@github.com:org/repo.git",
		},
		{
			name: "host ending in dot git is not a repository",
			in:   "https://forge.git/org/repo/",
			want: "https://forge.git/org/repo",
		},
		{
			name: "first dot git segment names the repository",
			in:   "https://example.com/org/repo.git/sub/inner.git",
			want: urlExampleRepoGit,
		},
		{ //nolint:gosec // G101: fake credential; the test checks it is dropped
			name: "credentials dropped for other hosts",
			in:   "https://user:secret@example.com/a/b",
			want: "https://example.com/a/b",
		},
		{
			name: "unparsable url trims trailing slash",
			in:   urlUnparsable,
			want: "http://[::1",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, url.NormalizeURL(tt.in))
		})
	}
}

func TestNormalizeURL_Idempotent(t *testing.T) {
	t.Parallel()

	inputs := []string{
		"https://github.com/org/repo/tree/main",
		"https://example.com/org/repo.git/tree/main",
		"https://registry.example.com/a/b/",
		"example.com/org/repo/",
	}
	for _, in := range inputs {
		once := url.NormalizeURL(in)
		assert.Equal(t, once, url.NormalizeURL(once), "input %q", in)
	}
}

func TestSanitizeURL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		in   string
		want string
	}{
		{ //nolint:gosec // G101: fake credential; the test checks it is redacted
			name: "password redacted",
			in:   "https://user:s3cret@example.com/repo.git",
			want: "https://user:xxxxx@example.com/repo.git",
		},
		{
			name: "username only kept",
			in:   "https://user@example.com/repo.git",
			want: "https://user@example.com/repo.git",
		},
		{
			name: "no credentials unchanged",
			in:   "https://example.com/repo.git",
			want: "https://example.com/repo.git",
		},
		{
			name: "unparsable returned as is",
			in:   urlUnparsable,
			want: urlUnparsable,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := url.SanitizeURL(tt.in)
			assert.Equal(t, tt.want, got)
			assert.NotContains(t, got, "s3cret")
		})
	}
}
