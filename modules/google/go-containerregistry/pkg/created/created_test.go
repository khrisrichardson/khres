// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package created_test

import (
	"encoding/pem"
	"io"
	"log"
	"net/http/httptest"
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

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/roots"
	"github.com/khrisrichardson/khres/modules/google/go-containerregistry/pkg/created"
)

// builtAt returns an image that says it was built at.
func builtAt(t *testing.T, at time.Time) ggcrv1.Image {
	t.Helper()

	img, err := random.Image(1, 1)
	if err != nil {
		t.Fatal(err)
	}

	if img, err = mutate.CreatedAt(img, ggcrv1.Time{Time: at}); err != nil {
		t.Fatal(err)
	}

	return img
}

// An image's date is read by its digest, from its linux/amd64 config when it has
// several platforms. A date from before there were images is none, and an image that
// the registry does not have is an error.
func TestAt(t *testing.T) {
	server := httptest.NewServer(registry.New(registry.Logger(log.New(io.Discard, "", 0))))
	t.Cleanup(server.Close)

	repo, err := name.NewRepository(strings.TrimPrefix(server.URL, "http://") + "/o/x")
	if err != nil {
		t.Fatal(err)
	}

	built := time.Date(2026, 12, 28, 6, 30, 0, 0, time.UTC)
	platform := func(architecture string, at time.Time) mutate.IndexAddendum {
		return mutate.IndexAddendum{
			Add:      builtAt(t, at),
			Platform: &ggcrv1.Platform{OS: "linux", Architecture: architecture},
		}
	}

	index := mutate.AppendManifests(empty.Index,
		platform("arm64", built.AddDate(0, 0, -9)), platform("amd64", built))
	if err = remote.WriteIndex(repo.Tag("several"), index); err != nil {
		t.Fatal(err)
	}

	digest, err := index.Digest()
	if err != nil {
		t.Fatal(err)
	}

	if err = remote.Write(repo.Tag("undated"), builtAt(t, time.Unix(0, 0))); err != nil {
		t.Fatal(err)
	}

	for image, want := range map[string]time.Time{
		repo.Digest(digest.String()).String(): built,
		repo.Tag("undated").String():          {},
	} {
		if got, err := created.At(t.Context(), image); err != nil || !got.Equal(want) {
			t.Errorf("At(%s) = %s, %v; want %s", image, got, err, want)
		}
	}

	if got, err := created.At(t.Context(), repo.Tag("none").String()); err == nil {
		t.Errorf("At of no image = %s; want an error", got)
	}
}

// A registry whose certificate no usual authority signed is read with its root alone.
func TestAt_Root(t *testing.T) {
	server := httptest.NewTLSServer(registry.New(registry.Logger(log.New(io.Discard, "", 0))))
	t.Cleanup(server.Close)

	server.Config.ErrorLog = log.New(io.Discard, "", 0)

	host := strings.TrimPrefix(server.URL, "https://")

	tag, err := name.NewTag(host + "/o/x:v1")
	if err != nil {
		t.Fatal(err)
	}

	built := time.Date(2026, 12, 28, 6, 30, 0, 0, time.UTC)
	if err = remote.Write(tag, builtAt(t, built),
		remote.WithTransport(server.Client().Transport)); err != nil {
		t.Fatal(err)
	}

	trusted, err := roots.Parse(map[string]string{host + "/ca.crt": string(pem.EncodeToMemory(
		&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}))})
	if err != nil {
		t.Fatal(err)
	}

	if got, err := created.At(roots.With(t.Context(), trusted), tag.String()); err != nil ||
		!got.Equal(built) {
		t.Errorf("At with its root = %s, %v; want %s", got, err, built)
	}

	if got, err := created.At(t.Context(), tag.String()); err == nil ||
		!strings.Contains(err.Error(), "certificate") {
		t.Errorf("At without its root = %s, %v; want its certificate refused", got, err)
	}
}
