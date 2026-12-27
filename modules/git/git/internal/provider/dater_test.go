// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/go-git/go-git/v5/plumbing"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/khrisrichardson/khres/modules/git/git/internal/gittest"
	ktransform "github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/transform"
)

// day is a day, for spacing commits.
const day = 24 * time.Hour

// t0 is the first commit's time in these tests.
var t0 = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

// TestRemoteDater_Released dates an annotated tag by its tagger and a lightweight
// one by its commit's committer.
func TestRemoteDater_Released(t *testing.T) {
	r := gittest.New(t)
	c1 := r.CommitAt("one", t0)
	c2 := r.CommitAt("two", t0.Add(day))
	r.AnnotatedTagAt("v1.0.0", c1, t0.Add(2*day))
	r.LightweightTag("v1.1.0", c2)

	d := &RemoteDater{URL: r.URL()}
	at, err := d.Released(context.Background(),
		plumbing.NewHashReference(plumbing.NewTagReferenceName("v1.0.0"), c1))
	require.NoError(t, err)
	assert.True(t, at.Equal(t0.Add(2*day)), at)

	at, err = d.Released(context.Background(),
		plumbing.NewHashReference(plumbing.NewTagReferenceName("v1.1.0"), c2))
	require.NoError(t, err)
	assert.True(t, at.Equal(t0.Add(day)), at)

	_, err = d.Released(context.Background(),
		plumbing.NewHashReference(plumbing.NewTagReferenceName("v1.1.0"), c1))
	require.ErrorContains(t, err, "which it was listed at")
}

// TestRemoteDater_Before walks a branch back past the commits after the cutoff,
// fetching its history only when its head is one of them.
func TestRemoteDater_Before(t *testing.T) {
	r := gittest.New(t)
	c1 := r.CommitAt("one", t0)
	c2 := r.CommitAt("two", t0.Add(day))
	c3 := r.CommitAt("three", t0.Add(2*day))
	r.Branch("main", c3)
	head := plumbing.NewHashReference(plumbing.NewBranchReferenceName("main"), c3)
	d := &RemoteDater{URL: r.URL()}

	ref, passed, err := d.Before(context.Background(), head, t0.Add(2*day))
	require.NoError(t, err)
	assert.Equal(t, c3, ref.Hash())
	assert.Empty(t, passed)

	ref, passed, err = d.Before(context.Background(), head, t0.Add(day))
	require.NoError(t, err)
	assert.Equal(t, c2, ref.Hash())
	assert.Equal(t, head.Name(), ref.Name())
	assert.Equal(t, []string{c3.String()}, keys(passed))

	_, passed, err = d.Before(context.Background(), head, t0.Add(-day))
	require.ErrorIs(t, err, ktransform.ErrNoneOldEnough)
	assert.ElementsMatch(t, []string{c1.String(), c2.String(), c3.String()}, keys(passed))
}

// TestRemoteDater_BeforeUndated passes over a commit whose time says nothing of when
// it was made.
func TestRemoteDater_BeforeUndated(t *testing.T) {
	r := gittest.New(t)
	c1 := r.CommitAt("one", t0)
	c2 := r.CommitAt("two", time.Unix(0, 0))
	r.Branch("main", c2)
	head := plumbing.NewHashReference(plumbing.NewBranchReferenceName("main"), c2)

	ref, passed, err := (&RemoteDater{URL: r.URL()}).Before(context.Background(), head, t0)
	require.NoError(t, err)
	assert.Equal(t, c1, ref.Hash())
	assert.Equal(t, []string{c2.String()}, keys(passed))
}

// TestRemoteDater_GitHubRelease dates a tag of a github.com repository by its
// GitHub release, and finds no time for a tag without one.
func TestRemoteDater_GitHubRelease(t *testing.T) {
	published := t0.Add(5 * day)

	var auth string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		auth = req.Header.Get("Authorization")
		if req.URL.Path != "/repos/o/r/releases/tags/v1.0.0" {
			http.NotFound(w, req)

			return
		}

		_, _ = w.Write([]byte(`{"published_at":"` + published.Format(time.RFC3339) + `"}`))
	}))
	t.Cleanup(srv.Close)
	d := &RemoteDater{URL: "https://github.com/o/r.git", Token: "t", Client: to(t, srv.URL)}

	at, err := d.Released(context.Background(),
		plumbing.NewHashReference(plumbing.NewTagReferenceName("v1.0.0"), plumbing.ZeroHash))
	require.NoError(t, err)
	assert.True(t, at.Equal(published), at)
	assert.Equal(t, "Bearer t", auth)

	// No release: the zero time, so Released reads the date from Git.
	at, err = d.published(context.Background(), "o/r", "v0.9.0")
	require.NoError(t, err)
	assert.True(t, at.IsZero(), at)
}

func TestGithubRepo(t *testing.T) {
	for in, want := range map[string]string{
		"https://github.com/o/r.git":       "o/r",
		"https://GitHub.com/o/r":           "o/r",
		"https://github.com/o/r/x.git":     "",
		"https://gitlab.com/o/r.git":       "",
		"https://github.com.evil.test/o/r": "",
	} {
		got, ok := githubRepo(in)
		assert.Equal(t, want, got, in)
		assert.Equal(t, want != "", ok, in)
	}
}

// to returns a client that sends every request to base, as a stand-in for GitHub's API.
func to(t *testing.T, base string) *http.Client {
	t.Helper()

	u, err := url.Parse(base)
	require.NoError(t, err)

	return &http.Client{Transport: roundTrip(func(req *http.Request) (*http.Response, error) {
		req.URL.Scheme, req.URL.Host = u.Scheme, u.Host

		return http.DefaultTransport.RoundTrip(req)
	})}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func keys(m map[string]time.Time) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}

	return out
}
