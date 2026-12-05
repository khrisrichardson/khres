// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"context"
	"fmt"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/crane"
	"k8s.io/klog/v2"

	"github.com/khrisrichardson/khres/toolchains/google/go-containerregistry/api/v1alpha1"
)

// RemoteLister lists tags and resolves digests with go-containerregistry's crane
// package, in process, authenticating from the Docker config as the crane CLI does.
type RemoteLister struct{}

// options returns the options of every request: ctx, and the Docker config's
// credentials.
func options(ctx context.Context) []crane.Option {
	return []crane.Option{crane.WithContext(ctx), crane.WithAuthFromKeychain(authn.DefaultKeychain)}
}

// List returns every tag of the image, with Digest left empty; call Digest for the
// tags you select.
func (*RemoteLister) List(
	ctx context.Context, cfg *v1alpha1.OciRepository,
) ([]*OciMetadata, error) {
	klog.V(2).InfoS("listing OCI tags", "name", cfg.Name)
	tags, err := crane.ListTags(cfg.Name, options(ctx)...)
	if err != nil {
		return nil, fmt.Errorf("list the tags of %s: %w", cfg.Name, err)
	}
	items := make([]*OciMetadata, 0, len(tags))
	for _, tag := range tags {
		items = append(items, &OciMetadata{Tag: tag, Name: cfg.Name})
	}
	return items, nil
}

// Digest returns the digest of the given tag of the image: the index's, for a
// multi-platform tag.
func (*RemoteLister) Digest(
	ctx context.Context, cfg *v1alpha1.OciRepository, tag string,
) (string, error) {
	img := cfg.Name + ":" + tag
	klog.V(2).InfoS("resolving OCI digest", "img", img)
	digest, err := crane.Digest(img, options(ctx)...)
	if err != nil {
		return "", fmt.Errorf("resolve the digest of %s: %w", img, err)
	}
	return digest, nil
}
