// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package provider fetches upstream versions straight from the remote.
package provider

import (
	"context"
	"time"

	"github.com/khrisrichardson/khres/modules/google/go-containerregistry/api/v1alpha1"
)

// Lister lists the tags of an OCI image and resolves a tag to its digest.
type Lister interface {
	List(ctx context.Context, cfg *v1alpha1.OciRepository) ([]*OciMetadata, error)
	Digest(ctx context.Context, cfg *v1alpha1.OciRepository, tag string) (string, error)
}

// Annotator is a Lister that also reads the annotations of the manifest a
// digest of the image names: the index's, for a multi-platform image.
type Annotator interface {
	Annotations(
		ctx context.Context, cfg *v1alpha1.OciRepository, digest string,
	) (map[string]string, error)
}

// Dater is a Lister that also reads when an image was built: the created time
// its linux/amd64 config records, the zero time when it records none, or one no
// image can have, as an image built reproducibly may.
type Dater interface {
	Created(ctx context.Context, cfg *v1alpha1.OciRepository, tag string) (time.Time, error)
}
