// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"io"
	"testing"
	"time"

	ggcrv1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/tarball"
	"github.com/google/go-containerregistry/pkg/v1/types"
)

// layerTar returns a layer's tar archive holding one file, name, with content.
func layerTar(t *testing.T, name, content string) []byte {
	t.Helper()

	var b bytes.Buffer

	w := tar.NewWriter(&b)
	if err := w.WriteHeader(&tar.Header{
		Name: name, Mode: 0o755, Size: int64(len(content)), ModTime: time.Unix(sourceDateEpoch, 0),
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := io.WriteString(w, content); err != nil {
		t.Fatal(err)
	}

	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	return b.Bytes()
}

// exported returns an image of layers, as Dagger may export it: each layer
// compressed at level, and a history naming each by createdBy.
func exported(t *testing.T, layers [][]byte, level int, createdBy ...string) ggcrv1.Image {
	t.Helper()

	img := mutate.MediaType(empty.Image, types.OCIManifestSchema1)
	epoch := ggcrv1.Time{Time: time.Unix(sourceDateEpoch, 0).UTC()}

	for i, content := range layers {
		layer, err := tarball.LayerFromOpener(func() (io.ReadCloser, error) {
			return io.NopCloser(bytes.NewReader(content)), nil
		}, tarball.WithMediaType(types.OCILayer), tarball.WithCompressionLevel(level))
		if err != nil {
			t.Fatal(err)
		}

		img, err = mutate.Append(img, mutate.Addendum{
			Layer:   layer,
			History: ggcrv1.History{Created: epoch, CreatedBy: createdBy[i]},
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	cfg, err := img.ConfigFile()
	if err != nil {
		t.Fatal(err)
	}

	cfg = cfg.DeepCopy()
	cfg.Created = epoch
	cfg.OS, cfg.Architecture = "linux", "amd64"
	cfg.Config.Entrypoint = []string{"/transform"}

	img, err = mutate.ConfigFile(img, cfg)
	if err != nil {
		t.Fatal(err)
	}

	return img
}

func digestOf(t *testing.T, img ggcrv1.Image) ggcrv1.Hash {
	t.Helper()

	canon, err := canonical(img)
	if err != nil {
		t.Fatal(err)
	}

	d, err := canon.Digest()
	if err != nil {
		t.Fatal(err)
	}

	return d
}

// The same files and configuration give one canonical image, however the
// engine's cache described and compressed its layers: a layer it found on
// disk as it started is "rehydrated persisted snapshot", one it built is named
// by the operation that made it.
func TestCanonicalIgnoresTheCache(t *testing.T) {
	layers := [][]byte{
		layerTar(t, "etc/ssl/certs/ca-certificates.crt", "certificates"),
		layerTar(t, "transform", "binary"),
	}

	built := exported(t, layers, gzip.BestSpeed,
		"withfile /etc/ssl/certs/ca-certificates.crt", "withfile /transform transform")
	rehydrated := exported(t, layers, gzip.BestCompression,
		"rehydrated persisted snapshot", "rehydrated persisted snapshot")

	if a, b := digestOf(t, built), digestOf(t, rehydrated); a != b {
		t.Errorf("canonical gave %s and %s for the same files", a, b)
	}

	other := exported(t, [][]byte{layers[0], layerTar(t, "transform", "another binary")},
		gzip.BestSpeed, "withfile", "withfile")
	if digestOf(t, built) == digestOf(t, other) {
		t.Error("canonical gave one digest for two binaries")
	}
}

// A canonical image keeps its configuration and its layers' files, and drops
// its history.
func TestCanonicalKeeps(t *testing.T) {
	img := exported(t, [][]byte{layerTar(t, "transform", "binary")}, gzip.BestSpeed, "withfile")

	canon, err := canonical(img)
	if err != nil {
		t.Fatal(err)
	}

	before, err := img.ConfigFile()
	if err != nil {
		t.Fatal(err)
	}

	after, err := canon.ConfigFile()
	if err != nil {
		t.Fatal(err)
	}

	if len(after.History) != 0 {
		t.Errorf("history = %v, want none", after.History)
	}

	if !after.Created.Equal(before.Created.Time) ||
		after.Config.Entrypoint[0] != before.Config.Entrypoint[0] {
		t.Errorf("configuration = %+v, want %+v", after, before)
	}

	if len(after.RootFS.DiffIDs) != 1 || after.RootFS.DiffIDs[0] != before.RootFS.DiffIDs[0] {
		t.Errorf("diff IDs = %v, want %v", after.RootFS.DiffIDs, before.RootFS.DiffIDs)
	}

	if mt, err := canon.MediaType(); err != nil || mt != types.OCIManifestSchema1 {
		t.Errorf("media type = %s, %v, want %s", mt, err, types.OCIManifestSchema1)
	}
}
