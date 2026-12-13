// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/cenkalti/backoff/v5"
	gogit "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/transport"
	"github.com/go-git/go-git/v5/storage/memory"
	"k8s.io/klog/v2"

	"github.com/khrisrichardson/khres/toolchains/git/git/api/v1alpha1"
	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/core/util"
)

// Reference types of v1alpha1.GitRef.Type other than the default, tag.
const (
	refTypeBranch = "branch"
	refTypeCommit = "commit"
)

// defaultMaxTries bounds the attempts of a listing when MaxRetries is unset.
const defaultMaxTries = 5

// RemoteLister is the Lister that queries live Git remotes.
type RemoteLister struct {
	// MaxRetries bounds the attempts of a listing; zero means defaultMaxTries.
	MaxRetries uint
	Auth       transport.AuthMethod
}

// Exists reports whether the remote at url answers a reference listing
// within three seconds.
func (l *RemoteLister) Exists(ctx context.Context, url string) bool {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	// An ls-remote against a missing repository fails fast.
	_, err := gogit.NewRemote(memory.NewStorage(), &config.RemoteConfig{
		Name: "probe",
		URLs: []string{url},
	}).ListContext(ctx, &gogit.ListOptions{
		Auth: l.Auth,
	})
	if err != nil {
		// Not found, auth failures and timeouts all count as not existing.
		return false
	}

	return true
}

// List returns the branch, tag or, for a commit, all references of g, newest name first,
// retrying with exponential backoff. It keeps no per-call state, so it is safe for concurrent
// use.
func (l *RemoteLister) List(
	ctx context.Context, g *v1alpha1.GitRepository,
) ([]*plumbing.Reference, error) {
	targetURL := g.URL
	klog.V(2).InfoS("remote list start", "url", util.SanitizeURL(targetURL), "type", g.Ref.Type)

	rem := gogit.NewRemote(memory.NewStorage(), &config.RemoteConfig{
		Name: "origin",
		URLs: []string{targetURL},
	})

	operation := func() ([]*plumbing.Reference, error) {
		// AppendPeeled lists each annotated tag's commit next to it, for PeelTags.
		return rem.ListContext(ctx, &gogit.ListOptions{
			Auth:          l.Auth,
			Timeout:       180,
			PeelingOption: gogit.AppendPeeled,
		})
	}

	rfs, err := backoff.Retry(ctx, operation,
		backoff.WithMaxTries(cmp.Or(l.MaxRetries, defaultMaxTries)),
		backoff.WithMaxElapsedTime(2*time.Minute),
	)
	if err != nil {
		return nil, fmt.Errorf("git list failed for %s: %w", util.SanitizeURL(targetURL), err)
	}

	switch g.Ref.Type {
	case refTypeBranch:
		rfs = FilterBranches(rfs)
	case refTypeCommit:
		// A remote lists only refs, so a commit is found through a branch or tag at it.
		rfs = append(FilterBranches(rfs), FilterTags(PeelTags(rfs))...)
	default:
		rfs = FilterTags(PeelTags(rfs))
	}

	// Newest name first.
	slices.SortFunc(rfs, func(a, b *plumbing.Reference) int {
		return strings.Compare(b.Name().Short(), a.Name().Short())
	})

	klog.V(2).InfoS("fetch complete", "url", util.SanitizeURL(targetURL), "count", len(rfs))

	return rfs, nil
}
