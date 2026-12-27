// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm/document"
	"github.com/khrisrichardson/khres/modules/sigstore/cosign/pkg/policy"

	"dagger/cosign-transform/internal/dagger"
)

// policyFiles is what Policy reads: the pins, the ImageVerificationConfigs
// among the YAML, .gitattributes, which says which files are generated, and
// the tool modules' records; and what it writes: the rules of the
// workspace's ImageVerificationConfig, wherever the workspace keeps it.
var policyFiles = declaration.Files{
	Inputs: slices.Concat(khrespins.Patterns,
		[]string{khrespins.MarkedFiles, declaration.AttributesFiles, "**/" + cli.File}),
	Outputs: []declaration.Output{{
		Kind: declaration.Shared, Paths: declaration.YAMLFiles,
		Part: document.FieldOfKind(policy.APIVersion, policy.Kind, "rules"),
	}},
}

// Policy drops from the workspace's policy every rule that governs nothing.
//
// The policy is the one hand-written YAML file that holds an
// ImageVerificationConfig, found by its kind wherever the workspace keeps it;
// with none, Policy changes nothing, and it fails on several, since by its
// kind alone none of them is the workspace's. A rule governs a pin when it is
// the first rule to match the image, or the repository of the GitHub release
// asset, that the pin names, as cosign-validate/signatures holds each pin to
// one. A rule no pin leads to stays only while it would govern the GitHub
// release of a tool module whose install form was chosen: a CLI built
// from source today goes back to its release once one qualifies, and who must
// sign that release is declared here, never inferred from its signature. A
// rule that denies or skips every image stays too, as a node's last rule does.
// Every other rule goes, with the comment above it, so the file never outlives
// what it governs. Its stale check fails on a rule that governs nothing.
// +generate
func (*CosignTransform) Policy(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, policyFiles, &cs, &err)

	src, err := directory.Resolved(ctx, ws, policyFiles)
	if err != nil {
		return nil, err
	}

	read := func(file string) (string, error) { return src.File(file).Contents(ctx) }

	own, ok, err := policy.File(ctx, src)
	if err != nil {
		return nil, err
	}

	if !ok {
		return src.Changes(src), nil
	}

	files, err := policy.Files(ctx, src)
	if err != nil {
		return nil, err
	}

	rules, err := policy.Read(files, read)
	if err != nil {
		return nil, err
	}

	pins, err := khrespins.Marked(ctx, treedirectory.Tree{Directory: src})
	if err != nil {
		return nil, err
	}

	refs, err := pinnedRefs(pins)
	if err != nil {
		return nil, err
	}

	releases, err := chosenReleases(ctx, src)
	if err != nil {
		return nil, err
	}

	governing := policy.Governing(rules, append(refs, releases...))

	contents, err := read(own)
	if err != nil {
		return nil, err
	}

	pruned, _, err := policy.Prune(contents, func(r policy.Rule) bool {
		return policy.NamesNone(r) || slices.ContainsFunc(governing, func(g policy.Rule) bool {
			return g.File == own && g.Line == r.Line
		})
	})
	if err != nil {
		return nil, fmt.Errorf("%s: %w", own, err)
	}

	return src.WithNewFile(own, pruned).Changes(src), nil
}

// pinnedRefs returns what a rule is matched against for each pin of pins: each
// reference by digest an image is pinned to, or the image itself when it is
// pinned by none, the repository of each GitHub release asset, and the
// release directory of each CodeRabbit archive.
func pinnedRefs(pins []marker.Pin) ([]string, error) {
	images, err := policy.ImageRefs(pins)
	if err != nil {
		return nil, err
	}

	var refs []string

	for _, image := range slices.Sorted(maps.Keys(images)) {
		if len(images[image]) == 0 {
			refs = append(refs, image)
		}

		refs = append(refs, images[image]...)
	}

	assets, err := policy.ReleaseAssets(pins)
	if err != nil {
		return nil, err
	}

	for i := range assets {
		refs = append(refs, assets[i].Repository())
	}

	return append(refs, policy.Archives(pins)...), nil
}

// chosenReleases returns the GitHub release repository, github.com/owner/repo,
// of every tool module in src whose install form was chosen, as its
// record says, so may be chosen again.
func chosenReleases(ctx context.Context, src *dagger.Directory) ([]string, error) {
	files, err := src.Glob(ctx, "**/"+cli.File)
	if err != nil {
		return nil, err
	}

	var repos []string

	for _, file := range files {
		contents, err := src.File(file).Contents(ctx)
		if err != nil {
			return nil, err
		}

		r, err := cli.Parse(contents)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}

		if repo := strings.TrimPrefix(r.CLI.Repo, "https://"); r.Install.Chosen() &&
			strings.HasPrefix(repo, "github.com/") {
			repos = append(repos, repo)
		}
	}

	return repos, nil
}
