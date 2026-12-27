// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/crane"
	ggcrv1 "github.com/google/go-containerregistry/pkg/v1"
	"k8s.io/klog/v2"

	"github.com/khrisrichardson/khres/modules/google/go-containerregistry/api/v1alpha1"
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

// Annotations returns the annotations of the manifest the given digest of the
// image names, as the registry serves it: the index's, for a multi-platform
// image, and none when it carries none.
func (*RemoteLister) Annotations(
	ctx context.Context, cfg *v1alpha1.OciRepository, digest string,
) (map[string]string, error) {
	img := cfg.Name + "@" + digest
	klog.V(2).InfoS("reading OCI annotations", "img", img)

	raw, err := crane.Manifest(img, options(ctx)...)
	if err != nil {
		return nil, fmt.Errorf("read the manifest of %s: %w", img, err)
	}

	// An image manifest and an index both keep their annotations in one
	// top-level field.
	var manifest struct {
		Annotations map[string]string `json:"annotations"`
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return nil, fmt.Errorf("read the manifest of %s: %w", img, err)
	}

	return manifest.Annotations, nil
}

// amd64 is the platform whose config Created reads from a multi-platform tag.
var amd64 = &ggcrv1.Platform{OS: "linux", Architecture: "amd64"}

// firstImage is the year of Docker's first release, 2013: no container image is
// older. A reproducible build writes a fixed date such as 1970-01-01 or 1980-01-01
// for when it ran, which says nothing of when.
const firstImage = 2013

// Created returns when the given tag of the image was built, as its config, the
// linux/amd64 one for a multi-platform tag, records it, and the zero time when that
// is before there were images.
func (*RemoteLister) Created(
	ctx context.Context, cfg *v1alpha1.OciRepository, tag string,
) (time.Time, error) {
	img := cfg.Name + ":" + tag
	klog.V(2).InfoS("reading OCI created time", "img", img)

	raw, err := crane.Config(img, append(options(ctx), crane.WithPlatform(amd64))...)
	if err != nil {
		return time.Time{}, fmt.Errorf("read the config of %s: %w", img, err)
	}

	var config ggcrv1.ConfigFile
	if err := json.Unmarshal(raw, &config); err != nil {
		return time.Time{}, fmt.Errorf("read the config of %s: %w", img, err)
	}

	if config.Created.UTC().Year() < firstImage {
		return time.Time{}, nil
	}

	return config.Created.Time, nil
}
