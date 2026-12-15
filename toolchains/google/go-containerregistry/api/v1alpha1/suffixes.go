// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package v1alpha1

// The setter suffixes a Transformer writes after its image, each with a part of
// the tag it resolves. The bare setter holds tag@digest.
const (
	// SuffixDigest is the digest the tag names.
	SuffixDigest = "@digest"
	// SuffixTag is the tag.
	SuffixTag = ":tag"
	// SuffixTagDigest is the tag and its digest, tag@digest.
	SuffixTagDigest = ":tag@digest"
	// SuffixName is the image's name, registry/repository.
	SuffixName = "?name"
	// SuffixNameTag is the image's name and tag.
	SuffixNameTag = "?name:tag"
	// SuffixNameDigest is the image's name and digest.
	SuffixNameDigest = "?name@digest"
	// SuffixNameTagDigest is the image's name, tag and digest.
	SuffixNameTagDigest = "?name:tag@digest"
	// SuffixAnnotation starts the suffix of one annotation of the manifest the
	// tag names, ?annotation/<key>, such as
	// ?annotation/org.opencontainers.image.revision.
	SuffixAnnotation = "?annotation/"
)

var (
	// TagSuffixes are the suffixes whose values name the tag, after the image's
	// name or not.
	TagSuffixes = []string{SuffixTag, SuffixTagDigest, SuffixNameTag, SuffixNameTagDigest}
	// ContentSuffixes are the suffixes whose values name what the tag names, its
	// digest, so a tag moved to another digest keeps the one and changes the other.
	ContentSuffixes = []string{SuffixDigest, SuffixTagDigest, SuffixNameDigest, SuffixNameTagDigest}
)
