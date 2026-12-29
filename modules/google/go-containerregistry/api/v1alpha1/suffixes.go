// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package v1alpha1

import "github.com/khrisrichardson/khres/modules/google/go-containerregistry/pkg/image"

// The setter suffixes a Transformer writes after its image, which package image
// describes.
const (
	// SuffixDigest is image.SuffixDigest.
	SuffixDigest = image.SuffixDigest
	// SuffixTag is image.SuffixTag.
	SuffixTag = image.SuffixTag
	// SuffixTagDigest is image.SuffixTagDigest.
	SuffixTagDigest = image.SuffixTagDigest
	// SuffixName is image.SuffixName.
	SuffixName = image.SuffixName
	// SuffixNameTag is image.SuffixNameTag.
	SuffixNameTag = image.SuffixNameTag
	// SuffixNameDigest is image.SuffixNameDigest.
	SuffixNameDigest = image.SuffixNameDigest
	// SuffixNameTagDigest is image.SuffixNameTagDigest.
	SuffixNameTagDigest = image.SuffixNameTagDigest
	// SuffixAnnotation is image.SuffixAnnotation.
	SuffixAnnotation = image.SuffixAnnotation
)

var (
	// TagSuffixes are image.TagSuffixes.
	TagSuffixes = image.TagSuffixes
	// ContentSuffixes are image.ContentSuffixes.
	ContentSuffixes = image.ContentSuffixes
)
