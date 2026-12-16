// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package v1alpha1

import "strings"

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
