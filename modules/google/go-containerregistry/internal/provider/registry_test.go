// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package provider_test

import (
	"context"
	"io"
	"log"
	"maps"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/registry"
	ggcrv1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/random"
	"github.com/google/go-containerregistry/pkg/v1/remote"

	"github.com/khrisrichardson/khres/modules/google/go-containerregistry/api/v1alpha1"
	"github.com/khrisrichardson/khres/modules/google/go-containerregistry/internal/provider"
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

	items, err := (&provider.RemoteLister{}).List(ctx, cfg)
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

	got, err := (&provider.RemoteLister{}).Digest(ctx, cfg, tag3220)
	if err != nil {
		t.Fatalf("Digest(image): %v", err)
	}

	if got != imgDigest.String() {
		t.Errorf("image digest = %s, want %s", got, imgDigest)
	}

	// A multi-arch tag resolves to the index digest, not to one platform's manifest.
	got, err = (&provider.RemoteLister{}).Digest(ctx, cfg, tag3238)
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

	_, err := (&provider.RemoteLister{}).Digest(ctx, &v1alpha1.OciRepository{Name: repo}, "9.9.9")
	if err == nil || !strings.HasPrefix(err.Error(), "resolve the digest of ") {
		t.Errorf("missing tag: err = %v, want a digest failure", err)
	}

	missing := &v1alpha1.OciRepository{Name: strings.TrimSuffix(repo, "alpine") + "nope"}
	if _, err = (&provider.RemoteLister{}).List(ctx, missing); err == nil ||
		!strings.HasPrefix(err.Error(), "list the tags of ") {
		t.Errorf("missing repo: err = %v, want a listing failure", err)
	}
}

// Created reads when a tag's image was built from its config, and takes a date from
// before there were images, which a reproducible build writes, for none.
func TestRemoteListerCreated(t *testing.T) {
	repo := startRegistry(t)
	built := time.Date(2026, 12, 9, 10, 8, 22, 0, time.UTC)
	first := time.Date(2013, 1, 1, 0, 0, 0, 0, time.UTC)

	for created, want := range map[time.Time]time.Time{
		built:                   built,
		first:                   first,
		first.Add(-time.Second): {},
		time.Date(1980, 1, 2, 0, 0, 0, 0, time.UTC): {},
		time.Unix(0, 0): {},
		{}:              {},
	} {
		img, err := random.Image(layerBytes, 1)
		if err != nil {
			t.Fatalf("random image: %v", err)
		}

		if img, err = mutate.CreatedAt(img, ggcrv1.Time{Time: created}); err != nil {
			t.Fatalf("set created: %v", err)
		}

		ref, err := name.ParseReference(repo + ":v1")
		if err != nil {
			t.Fatalf("parse ref: %v", err)
		}

		if err = remote.Write(ref, img); err != nil {
			t.Fatalf("push %s: %v", ref, err)
		}

		got, err := (&provider.RemoteLister{}).Created(context.Background(),
			&v1alpha1.OciRepository{Name: repo}, "v1")
		if err != nil || !got.Equal(want) {
			t.Errorf("Created of an image dated %s = %s, %v; want %s", created, got, err, want)
		}
	}
}

// revisionKey is the annotation a version pointer names its commit by.
const revisionKey = "org.opencontainers.image.revision"

// Annotations reads the annotations of the manifest a digest names: a layerless
// pointer's image manifest, and a multi-platform tag's index, not a platform's.
func TestRemoteListerAnnotations(t *testing.T) {
	repo := startRegistry(t)
	ctx := context.Background()
	cfg := &v1alpha1.OciRepository{Name: repo}
	want := map[string]string{
		revisionKey:                       "0123456789abcdef0123456789abcdef01234567",
		"org.opencontainers.image.source": "https://github.com/owner/name",
	}

	pointer, ok := mutate.Annotations(empty.Image, want).(ggcrv1.Image)
	if !ok {
		t.Fatal("annotated image is not an image")
	}

	idx, err := random.Index(layerBytes, 1, platforms)
	if err != nil {
		t.Fatalf("random index: %v", err)
	}

	annotated, ok := mutate.Annotations(idx, want).(ggcrv1.ImageIndex)
	if !ok {
		t.Fatal("annotated index is not an index")
	}

	for tag, digest := range map[string]ggcrv1.Hash{
		"v0.2.0": write(t, repo+":v0.2.0", pointer),
		tag3238:  write(t, repo+":"+tag3238, annotated),
	} {
		listed, listErr := (&provider.RemoteLister{}).Annotations(ctx, cfg, digest.String())
		if listErr != nil || !maps.Equal(listed, want) {
			t.Errorf("Annotations(%s) = %v, %v; want %v", tag, listed, listErr, want)
		}
	}

	bare := pushImage(t, repo, tag3220)

	got, err := (&provider.RemoteLister{}).Annotations(ctx, cfg, bare.String())
	if err != nil || len(got) != 0 {
		t.Errorf("Annotations(unannotated) = %v, %v; want none", got, err)
	}

	_, err = (&provider.RemoteLister{}).Annotations(ctx, cfg, "sha256:"+strings.Repeat("0", 64))
	if err == nil || !strings.HasPrefix(err.Error(), "read the manifest of ") {
		t.Errorf("missing digest: err = %v, want a manifest failure", err)
	}
}

// write pushes an image or an index to ref and returns its digest.
func write(
	t *testing.T, ref string, artifact interface{ Digest() (ggcrv1.Hash, error) },
) ggcrv1.Hash {
	t.Helper()

	parsed, err := name.ParseReference(ref)
	if err != nil {
		t.Fatalf("parse ref: %v", err)
	}

	switch a := artifact.(type) {
	case ggcrv1.Image:
		err = remote.Write(parsed, a)
	case ggcrv1.ImageIndex:
		err = remote.WriteIndex(parsed, a)
	}

	if err != nil {
		t.Fatalf("push %s: %v", ref, err)
	}

	digest, err := artifact.Digest()
	if err != nil {
		t.Fatalf("digest: %v", err)
	}

	return digest
}
