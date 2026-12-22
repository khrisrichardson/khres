// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package kustomization

import (
	"context"
	"slices"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// Roots are the workspace's root kustomizations, as a collection: each one no
// other builds on, which kustomize build takes, keyed by its directory and
// reading what its build reaches, each kustomization it builds on with what
// that names, as References finds them. A root at or under what
// BuiltElsewhere finds is another tool's to build, and none of them.
const Roots = "kustomize:roots"

//nolint:gochecknoinits // an owner registers its collection in init, as a database/sql driver does
func init() {
	discovery.Register(&discovery.Discovery{
		StandsIn:  Roots,
		From:      kustomizations(),
		Within:    []string{References},
		Items:     roots,
		Excluding: []string{BuiltElsewhere},
	})
}

// roots returns the root kustomizations of source, each keyed by its
// directory, with the patterns of what its build reaches.
func roots(ctx context.Context, source tree.Tree) (map[string][]string, error) {
	ks, err := read(ctx, source)
	if err != nil {
		return nil, err
	}

	included := map[string]bool{}

	for dir, k := range ks {
		for _, d := range k.Dirs(dir) {
			included[d] = true
		}
	}

	out := map[string][]string{}

	for dir := range ks {
		if included[dir] {
			continue
		}

		var patterns []string

		for _, d := range reached(dir, func(d string) (*Kustomization, bool) {
			k, ok := ks[d]

			return k, ok
		}) {
			patterns = append(patterns, reads(d, ks[d])...)
		}

		slices.Sort(patterns)
		out[dir] = slices.Compact(patterns)
	}

	return out, nil
}

// reached returns the directories of the kustomizations a build of root
// builds on, root's first, each once: root's, then the directories each one
// names, as Dirs reads them, that hold a kustomization, as of tells by
// returning it.
func reached(root string, of func(dir string) (*Kustomization, bool)) []string {
	var out []string

	seen := map[string]bool{}
	dirs := []string{root}

	for len(dirs) > 0 {
		dir := dirs[0]
		dirs = dirs[1:]

		if seen[dir] {
			continue
		}

		seen[dir] = true

		k, ok := of(dir)
		if !ok {
			continue
		}

		out = append(out, dir)
		dirs = append(dirs, k.Dirs(dir)...)
	}

	return out
}
