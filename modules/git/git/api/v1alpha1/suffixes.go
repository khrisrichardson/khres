// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package v1alpha1

// The setter suffixes a Transformer writes after its repository's URL, each with
// a part of the reference it resolves.
const (
	// SuffixHashShort is its commit's abbreviated object ID.
	SuffixHashShort = "?ref/hash/short"
	// SuffixHashString is its commit's object ID.
	SuffixHashString = "?ref/hash/string"
	// SuffixNameShort is its short name, such as v1.2.3.
	SuffixNameShort = "?ref/name/short"
	// SuffixNameString is its full name, such as refs/tags/v1.2.3.
	SuffixNameString = "?ref/name/string"
	// SuffixTargetShort is the short name of the reference a symbolic reference
	// names, or the abbreviated object ID of any other reference's commit.
	SuffixTargetShort = "?ref/target/short"
	// SuffixTargetString is the full name of the reference a symbolic reference
	// names, or the object ID of any other reference's commit.
	SuffixTargetString = "?ref/target/string"
)

var (
	// TagSuffixes are the suffixes whose values name the tag.
	TagSuffixes = []string{SuffixNameShort, SuffixNameString}
	// ContentSuffixes are the suffixes whose values name what the tag names, its
	// commit, so a tag moved to another commit keeps the one and changes the other.
	ContentSuffixes = []string{SuffixHashShort, SuffixHashString}
)
