// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"net/url"
	"slices"
	"strings"
	"sync"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	pinsapply "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/apply"
)

// wolfiPackages starts the purl of a Wolfi package.
const wolfiPackages = "pkg:apk/wolfi/"

// wolfiVersion returns what reads how a version of a Wolfi package stands, by
// list, which returns the versions Wolfi has of the packages it is given, as
// name=version. It asks once, of every Wolfi package source pins, since each
// answer reads Wolfi's whole index; an answer that failed fails every package.
func wolfiVersion(
	source tree.Tree, list func(ctx context.Context, names []string) ([]string, error),
) pinsapply.ReadVersion {
	var (
		once   sync.Once
		listed []string
		failed error
	)

	return func(ctx context.Context, name, version string) (pinsapply.Standing, error) {
		once.Do(func() {
			var names []string
			if names, failed = wolfiNames(ctx, source); failed == nil {
				listed, failed = list(ctx, names)
			}
		})

		switch {
		case failed != nil:
			return pinsapply.Standing{}, failed
		case !slices.Contains(listed, name+"="+version):
			return pinsapply.Standing{
				Missing: "Wolfi's index does not list it for every architecture",
			}, nil
		}

		return pinsapply.Standing{}, nil
	}
}

// wolfiNames returns the names of the Wolfi packages source pins, sorted.
func wolfiNames(ctx context.Context, source tree.Tree) ([]string, error) {
	marked, err := khrespins.Marked(ctx, source)
	if err != nil {
		return nil, err
	}

	var names []string

	for i := range marked {
		escaped, ok := strings.CutPrefix(marked[i].Purl, wolfiPackages)
		if !ok {
			continue
		}

		name, err := url.PathUnescape(escaped)
		if err != nil {
			return nil, err
		}

		names = append(names, name)
	}

	slices.Sort(names)

	return slices.Compact(names), nil
}
