// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package tags

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"

	"github.com/google/go-containerregistry/pkg/name"
	ggcrv1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/remote/transport"
)

const (
	// predicateKey is the annotation of a Sigstore bundle, stored beside an image, that says
	// what kind of statement it holds.
	predicateKey = "dev.sigstore.bundle.predicateType"
	// provenanceType is the kind of SLSA provenance.
	provenanceType = "https://slsa.dev/provenance/v1"
)

// ErrUnpublished is why an image has no versions: its registry has no such image that
// anyone may read. A registry says the same of one it has never had and of a private one.
var ErrUnpublished = errors.New("the registry has no public image of that name")

// Versions returns the releases of image, a name without a tag, that are not before since,
// from the oldest.
func Versions(ctx context.Context, image, since string) ([]string, error) {
	repository, err := name.NewRepository(image)
	if err != nil {
		return nil, fmt.Errorf("read an image's name: %w", err)
	}

	listed, err := remote.List(repository, remote.WithContext(ctx))
	if err != nil {
		var refused *transport.Error
		if errors.As(err, &refused) && slices.Contains([]int{
			http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound,
		}, refused.StatusCode) {
			return nil, fmt.Errorf("%s: %w", image, ErrUnpublished)
		}

		return nil, fmt.Errorf("list the tags of %s: %w", image, err)
	}

	return Released(listed, since), nil
}

// Attested returns the reference by digest of image at version, and whether anyone signed
// provenance of it. Who did is for its caller to verify.
func Attested(ctx context.Context, image, version string) (ref string, ok bool, err error) {
	tag, err := name.NewTag(image + ":" + version)
	if err != nil {
		return "", false, fmt.Errorf("read an image's name: %w", err)
	}

	at, err := remote.Head(tag, remote.WithContext(ctx))
	if err != nil {
		return "", false, fmt.Errorf("look up %s: %w", tag, err)
	}

	digest := tag.Digest(at.Digest.String())

	index, err := remote.Referrers(digest, remote.WithContext(ctx))
	if err != nil {
		return "", false, fmt.Errorf("list what is signed of %s: %w", digest, err)
	}

	beside, err := index.IndexManifest()
	if err != nil {
		return "", false, fmt.Errorf("read what is signed of %s: %w", digest, err)
	}

	return digest.String(), slices.ContainsFunc(beside.Manifests, func(d ggcrv1.Descriptor) bool {
		return d.Annotations[predicateKey] == provenanceType
	}), nil
}
