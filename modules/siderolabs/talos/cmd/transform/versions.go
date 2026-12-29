// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
	"github.com/khrisrichardson/khres/modules/siderolabs/talos/pkg/bounds"
	"github.com/khrisrichardson/khres/modules/siderolabs/talos/pkg/releases"

	"dagger/talos-transform/internal/dagger"
)

// kubernetesVersionsFiles is what KubernetesVersions reads, the pins and the update
// policy, and writes: a region of the policy.
var kubernetesVersionsFiles = declaration.Files{
	Inputs: []string{releases.Files, policy.File},
	Outputs: []declaration.Output{{
		Kind: declaration.Shared, Paths: []string{policy.File},
		Part: declaration.LineCommentRegions(bounds.CommentPrefix, bounds.Region),
	}},
}

// KubernetesVersions holds each cluster's Kubernetes to the versions its Talos supports.
//
// The clusters setting names the files that pin each cluster. For each it writes a rule
// into update-policy.yaml, between the lines "# BEGIN talos-transform/kubernetes-versions"
// and "# END talos-transform/kubernetes-versions", which stand after the last rule someone
// wrote. The rule gives the pins of Kubernetes, and of the images a node runs at its
// version, the range that the Talos release those files pin supports, by the release's own
// compatibility package. So nobody copies Talos's table by hand, and a Talos that moves
// takes the range with it.
//
// It only narrows what a pin may move to: one that moves to patches goes on doing so, and
// one that a rule holds stays held. It fails for a cluster whose files pin no Talos or no
// Kubernetes, and for a later rule that would undo its own. With no cluster named, it
// changes nothing.
// +generate
func (t *TalosTransform) KubernetesVersions(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, kubernetesVersionsFiles, &cs, &err)

	source, err := directory.Resolved(ctx, ws, kubernetesVersionsFiles)
	if err != nil {
		return nil, err
	}

	edits, err := bounds.Rules(
		ctx, treedirectory.Tree{Directory: source}, t.Clusters, kubernetesRelease)
	if err != nil {
		return nil, err
	}

	return treedirectory.Edit(ctx, source, edits)
}
