// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"strings"

	"github.com/go-git/go-git/v5/plumbing"
)

// FilterBranches returns the branch references in rfs.
func FilterBranches(rfs []*plumbing.Reference) []*plumbing.Reference {
	var filtered []*plumbing.Reference

	for _, rf := range rfs {
		if rf.Name().IsBranch() {
			filtered = append(filtered, rf)
		}
	}

	return filtered
}

// FilterTags returns the tag references in rfs.
func FilterTags(rfs []*plumbing.Reference) []*plumbing.Reference {
	var filtered []*plumbing.Reference

	for _, rf := range rfs {
		if rf.Name().IsTag() {
			filtered = append(filtered, rf)
		}
	}

	return filtered
}

// peeledSuffix marks the entry a remote lists, next to an annotated tag, for the
// commit that tag points to.
const peeledSuffix = "^{}"

// PeelTags folds each annotated tag's peeled entry into the tag, so the tag's hash
// is its commit rather than the tag object, and drops the peeled entries.
// Lightweight tags, which have no peeled entry, are kept as they are.
func PeelTags(rfs []*plumbing.Reference) []*plumbing.Reference {
	commits := map[plumbing.ReferenceName]plumbing.Hash{}

	for _, rf := range rfs {
		if name, ok := strings.CutSuffix(string(rf.Name()), peeledSuffix); ok {
			commits[plumbing.ReferenceName(name)] = rf.Hash()
		}
	}

	peeled := make([]*plumbing.Reference, 0, len(rfs))
	for _, rf := range rfs {
		if strings.HasSuffix(string(rf.Name()), peeledSuffix) {
			continue
		}

		if commit, ok := commits[rf.Name()]; ok && rf.Type() == plumbing.HashReference {
			rf = plumbing.NewHashReference(rf.Name(), commit)
		}

		peeled = append(peeled, rf)
	}

	return peeled
}
