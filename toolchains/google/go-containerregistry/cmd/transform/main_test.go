// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/toolchains/google/go-containerregistry/api/v1alpha1"
	"github.com/khrisrichardson/khres/toolchains/google/go-containerregistry/internal/provider"
	"github.com/khrisrichardson/khres/toolchains/google/go-containerregistry/internal/transform"
	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/krm"
)

const (
	fileMode = 0o600
	digest   = "sha256:feedface"
)

// tags are the tags fakeLister lists.
var tags = []string{"1.0.0", "1.4.2", "latest"}

const manifest = `apiVersion: apps/v1
kind: Deployment
metadata:
  name: web
spec:
  template:
    spec:
      containers:
      - name: app
        image: gcr.io/distroless/base:1.0.0 # kpt-set: ${gcr.io/distroless/base?name:tag@digest}
`

// fakeLister answers every listing with tags and every digest with digest, so no
// registry is reached: the setter names gcr.io, on the transformer's host allowlist.
type fakeLister struct{}

func (fakeLister) List(
	_ context.Context, cfg *v1alpha1.OciRepository,
) ([]*provider.OciMetadata, error) {
	items := make([]*provider.OciMetadata, 0, len(tags))
	for _, tag := range tags {
		items = append(items, &provider.OciMetadata{Tag: tag, Name: cfg.Name})
	}

	return items, nil
}

func (fakeLister) Digest(context.Context, *v1alpha1.OciRepository, string) (string, error) {
	return digest, nil
}

// krm.Main, as main runs it, reads the package directory, updates the setter through
// the lister and writes the file and the audit results back.
func TestMainUpdatesPackage(t *testing.T) {
	pkg := t.TempDir()

	path := filepath.Join(pkg, "deploy.yaml")
	if err := os.WriteFile(path, []byte(manifest), fileMode); err != nil {
		t.Fatalf("write manifest: %v", err)
	}

	results := filepath.Join(t.TempDir(), "results")

	oldArgs := os.Args

	t.Cleanup(func() { os.Args = oldArgs })

	os.Args = []string{"transform", "--results-dir", results, pkg}

	if err := krm.Main(transform.NewKind(transform.WithLister(fakeLister{}))); err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(path) //nolint:gosec // G304: path is under t.TempDir
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}

	want := "image: gcr.io/distroless/base:1.4.2@" + digest + " # kpt-set:"
	if !strings.Contains(string(got), want) {
		t.Errorf("deploy.yaml:\n%s\nwant %q", got, want)
	}

	audit, err := os.ReadFile(filepath.Join(results, "results.yaml")) //nolint:gosec // G304
	if err != nil {
		t.Fatalf("read results: %v", err)
	}

	if !strings.Contains(string(audit), "updated to 1.4.2") {
		t.Errorf("results.yaml:\n%s\nwant the update recorded", audit)
	}
}
