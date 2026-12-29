// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package tags

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"

	"github.com/google/go-containerregistry/pkg/authn"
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

var (
	// ErrUnpublished is why an image has no versions: its registry has no image of that name
	// that anyone may read.
	ErrUnpublished = errors.New("the registry has no public image of that name")
	// ErrRefused is why an image's versions are not known. GitHub's registry says it of an
	// image it has never had as well, which Absent tells apart.
	ErrRefused = errors.New("the registry refuses to say which versions it has of the image")
)

// Versions returns the releases of image, a name without a tag, that are not before since,
// from the oldest.
func Versions(ctx context.Context, image, since string) ([]string, error) {
	listed, err := list(ctx, image)
	if err != nil {
		return nil, err
	}

	return Released(listed, since), nil
}

// Absent reports whether the registry has no public image of that name, given beside, one
// that it has and lets anyone read. GitHub's registry gives nobody leave to pull an image
// that is not there, as it gives a stranger none for a private one. Asked with the leave to
// pull another, it says that it knows no image of the name. Any other answer is an error,
// since it says nothing of whether the image is there.
func Absent(ctx context.Context, image, beside string) (bool, error) {
	other, err := name.NewRepository(beside)
	if err != nil {
		return false, fmt.Errorf("read an image's name: %w", err)
	}

	allowed, err := transport.NewWithContext(ctx, other.Registry, authn.Anonymous,
		remote.DefaultTransport, []string{other.Scope(transport.PullScope)})
	if err != nil {
		return false, fmt.Errorf("ask for leave to pull %s: %w", beside, err)
	}

	_, err = list(ctx, image, remote.WithTransport(allowed))
	if errors.Is(err, ErrUnpublished) {
		return true, nil
	}

	return false, err
}

// list returns the tags of image, a name without a tag, as its registry lists them.
func list(ctx context.Context, image string, options ...remote.Option) ([]string, error) {
	repository, err := name.NewRepository(image)
	if err != nil {
		return nil, fmt.Errorf("read an image's name: %w", err)
	}

	listed, err := remote.List(repository, append(options, remote.WithContext(ctx))...)
	if err == nil {
		return listed, nil
	}

	if answered, ok := errors.AsType[*transport.Error](err); ok {
		switch answered.StatusCode {
		case http.StatusNotFound:
			return nil, fmt.Errorf("%s: %w", image, ErrUnpublished)
		case http.StatusUnauthorized, http.StatusForbidden:
			return nil, fmt.Errorf("%s: %w: %w", image, ErrRefused, err)
		}
	}

	return nil, fmt.Errorf("list the tags of %s: %w", image, err)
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
