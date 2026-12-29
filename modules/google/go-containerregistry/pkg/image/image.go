// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package image reads the setters that pin an OCI image: the image one names,
// its suffix, and the reference by digest it is pinned to. It imports the
// standard library alone and reads no network.
package image

import "strings"

// Hosts are the registries an image setter may name, the one list of them.
var Hosts = []string{
	"cgr.dev",
	"cr.step.sm",
	"docker.io",
	"gcr.io",
	"ghcr.io",
	"mirror.gcr.io",
	"oci.external-secrets.io",
	"public.ecr.aws",
	"quay.io",
	"reg.kyverno.io",
	"registry.dagger.io",
	"registry.gitlab.com",
	"registry.k8s.io",
	"us-docker.pkg.dev",
}

// The setter suffixes that follow an image, each with a part of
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

// SplitSetter splits an image setter into the image and its suffix: the part from the first
// ?, the : after the last /, or @, and "" for the bare setter. The transformer writes a value
// for the bare setter and for each suffix its OCI metadata names, such as :tag@digest or
// ?name:tag, and one for each ?semver/<part> of a SemVer tag. The split is by that grammar,
// not by a list of the suffixes, so a suffix the transformer adds later still leaves the image
// whole, and a registry's port is never taken for a tag.
func SplitSetter(setter string) (image, suffix string) {
	cut := len(setter)
	if i := strings.IndexAny(setter, "?@"); i >= 0 {
		cut = i
	}

	if i := strings.LastIndex(setter[:cut], ":"); i > strings.LastIndex(setter[:cut], "/") {
		cut = i
	}

	return setter[:cut], setter[cut:]
}

// PinnedRef returns the image a setter names and, when its pinned value carries a digest, the
// reference by digest, which is what a signature is verified against. The bare setter and
// :tag@digest pin tag@digest, so the reference is the image at that; ?name@digest and
// ?name:tag@digest pin the whole reference; @digest pins the digest alone. Every other suffix
// pins no digest, and ref is empty. So is a value that has none, such as the bare tag the
// transformer writes before it knows the digest.
func PinnedRef(setter, value string) (image, ref string) {
	image, suffix := SplitSetter(setter)
	switch suffix {
	case "", SuffixTagDigest:
		if strings.Contains(value, "@sha256:") {
			ref = image + ":" + value
		}
	case SuffixNameDigest, SuffixNameTagDigest:
		if strings.Contains(value, "@sha256:") {
			ref = value
		}
	case SuffixDigest:
		if strings.HasPrefix(value, "sha256:") {
			ref = image + "@" + value
		}
	}

	return image, ref
}
