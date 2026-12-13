// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"context"
	"io"
	"log"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/registry"
	ggcrv1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/random"
	"github.com/google/go-containerregistry/pkg/v1/remote"

	"github.com/khrisrichardson/khres/toolchains/google/go-containerregistry/api/v1alpha1"
)

// Sizes of the random images pushed to the test registry.
const (
	layerBytes = 256
	platforms  = 2
)

// startRegistry serves an in-memory OCI registry on loopback and returns the
// repository prefix, such as 127.0.0.1:41234/library/alpine. go-containerregistry
// talks plain HTTP to 127.0.0.1, and an empty Docker config holds no credentials,
// so no network is involved.
func startRegistry(t *testing.T) string {
	t.Helper()

	srv := httptest.NewServer(registry.New(registry.Logger(log.New(io.Discard, "", 0))))
	t.Cleanup(srv.Close)

	t.Setenv("DOCKER_CONFIG", t.TempDir())
	t.Setenv("HOME", t.TempDir())

	return strings.TrimPrefix(srv.URL, "http://") + "/library/alpine"
}

func pushImage(t *testing.T, repo, tag string) ggcrv1.Hash {
	t.Helper()

	img, err := random.Image(layerBytes, 1)
	if err != nil {
		t.Fatalf("random image: %v", err)
	}

	ref, err := name.ParseReference(repo + ":" + tag)
	if err != nil {
		t.Fatalf("parse ref: %v", err)
	}

	if err = remote.Write(ref, img); err != nil {
		t.Fatalf("push %s: %v", ref, err)
	}

	digest, err := img.Digest()
	if err != nil {
		t.Fatalf("digest: %v", err)
	}

	return digest
}

func pushIndex(t *testing.T, repo, tag string) ggcrv1.Hash {
	t.Helper()

	idx, err := random.Index(layerBytes, 1, platforms)
	if err != nil {
		t.Fatalf("random index: %v", err)
	}

	ref, err := name.ParseReference(repo + ":" + tag)
	if err != nil {
		t.Fatalf("parse ref: %v", err)
	}

	if err = remote.WriteIndex(ref, idx); err != nil {
		t.Fatalf("push index %s: %v", ref, err)
	}

	digest, err := idx.Digest()
	if err != nil {
		t.Fatalf("index digest: %v", err)
	}

	return digest
}

func TestRemoteListerAgainstRegistry(t *testing.T) {
	repo := startRegistry(t)
	ctx := context.Background()
	cfg := &v1alpha1.OciRepository{Name: repo}

	imgDigest := pushImage(t, repo, tag3220)
	idxDigest := pushIndex(t, repo, tag3238)

	items, err := (&RemoteLister{}).List(ctx, cfg)
	if err != nil {
		t.Fatalf("List: %v", err)
	}

	tags := make([]string, 0, len(items))
	for _, it := range items {
		if it.Name != repo || it.Digest != "" {
			t.Errorf("item = %+v, want name %q and no digest", it, repo)
		}

		tags = append(tags, it.Tag)
	}

	slices.Sort(tags)

	if !slices.Equal(tags, []string{tag3220, tag3238}) {
		t.Errorf("tags = %v, want [3.22.0 3.23.8]", tags)
	}

	got, err := (&RemoteLister{}).Digest(ctx, cfg, tag3220)
	if err != nil {
		t.Fatalf("Digest(image): %v", err)
	}

	if got != imgDigest.String() {
		t.Errorf("image digest = %s, want %s", got, imgDigest)
	}

	// A multi-arch tag resolves to the index digest, not to one platform's manifest.
	got, err = (&RemoteLister{}).Digest(ctx, cfg, tag3238)
	if err != nil {
		t.Fatalf("Digest(index): %v", err)
	}

	if got != idxDigest.String() {
		t.Errorf("index digest = %s, want %s", got, idxDigest)
	}
}

func TestRemoteListerRegistryErrors(t *testing.T) {
	repo := startRegistry(t)
	ctx := context.Background()

	pushImage(t, repo, tag3220)

	_, err := (&RemoteLister{}).Digest(ctx, &v1alpha1.OciRepository{Name: repo}, "9.9.9")
	if err == nil || !strings.HasPrefix(err.Error(), "resolve the digest of ") {
		t.Errorf("missing tag: err = %v, want a digest failure", err)
	}

	missing := &v1alpha1.OciRepository{Name: strings.TrimSuffix(repo, "alpine") + "nope"}
	if _, err = (&RemoteLister{}).List(ctx, missing); err == nil ||
		!strings.HasPrefix(err.Error(), "list the tags of ") {
		t.Errorf("missing repo: err = %v, want a listing failure", err)
	}
}

// Created reads when a tag's image was built from its config.
func TestRemoteListerCreated(t *testing.T) {
	repo := startRegistry(t)
	built := time.Date(2026, 12, 9, 10, 8, 22, 0, time.UTC)

	img, err := random.Image(layerBytes, 1)
	if err != nil {
		t.Fatalf("random image: %v", err)
	}

	if img, err = mutate.CreatedAt(img, ggcrv1.Time{Time: built}); err != nil {
		t.Fatalf("set created: %v", err)
	}

	ref, err := name.ParseReference(repo + ":v1")
	if err != nil {
		t.Fatalf("parse ref: %v", err)
	}

	if err = remote.Write(ref, img); err != nil {
		t.Fatalf("push %s: %v", ref, err)
	}

	got, err := (&RemoteLister{}).Created(context.Background(),
		&v1alpha1.OciRepository{Name: repo}, "v1")
	if err != nil || !got.Equal(built) {
		t.Errorf("Created = %s, %v; want %s", got, err, built)
	}
}
