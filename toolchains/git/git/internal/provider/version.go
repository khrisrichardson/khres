// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"github.com/go-git/go-git/v5/plumbing"

	"github.com/khrisrichardson/khres/toolchains/git/git/api/v1alpha1"
)

// GitMetadata exposes a resolved Git reference as setter values.
type GitMetadata struct {
	Ref *plumbing.Reference
}

// GetMetadata returns the reference's hash, name and target, keyed by setter path.
// The target of a symbolic reference is the reference it names; the target of a
// hash reference, such as a peeled tag, is its commit.
func (g GitMetadata) GetMetadata() map[string]string {
	hash := g.Ref.Hash().String()

	targetShort, target := hash[:7], hash
	if g.Ref.Type() == plumbing.SymbolicReference {
		targetShort, target = g.Ref.Target().Short(), g.Ref.Target().String()
	}

	return map[string]string{
		v1alpha1.SuffixHashShort:    hash[:7],
		v1alpha1.SuffixHashString:   hash,
		v1alpha1.SuffixNameShort:    g.Ref.Name().Short(),
		v1alpha1.SuffixNameString:   g.Ref.Name().String(),
		v1alpha1.SuffixTargetShort:  targetShort,
		v1alpha1.SuffixTargetString: target,
	}
}
