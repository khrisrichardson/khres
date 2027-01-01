// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package kustomization

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"sync"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// References stands, among the patterns a Files reads, for what the
// workspace's kustomizations build from, as kustomize reads them: each
// kustomization's directory, and the files and directories it names.
const References = "kustomize:references"

//nolint:gochecknoinits // an owner registers its stand-in in init, as a database/sql driver does
func init() {
	discovery.Register(&discovery.Discovery{
		StandsIn: References,
		From:     kustomizations(),
		Find:     referenced,
	})
}

// kustomizations returns the patterns of every kustomization of the workspace.
func kustomizations() []string {
	out := make([]string, 0, len(Files))
	for _, name := range Files {
		out = append(out, "**/"+name)
	}

	return out
}

// referenced returns the patterns of what the kustomizations of source build
// from: each one's directory, and each file or directory it names, as itself
// and as everything below it.
func referenced(ctx context.Context, source tree.Tree) ([]string, error) {
	ks, err := read(ctx, source)
	if err != nil {
		return nil, err
	}

	var out []string
	for dir, k := range ks {
		out = append(out, reads(dir, k)...)
	}

	slices.Sort(out)

	return slices.Compact(out), nil
}

// reads returns the patterns of what the kustomization k, in dir, builds from
// of its own: its directory, and each file or directory it names, as itself
// and as everything below it.
func reads(dir string, k *Kustomization) []string {
	named := tree.EachExactly(k.Named(dir))

	patterns := make([]string, 0, 1+2*len(named))
	patterns = append(patterns, tree.Exactly(dir)+"/**")

	for _, p := range named {
		patterns = append(patterns, p, p+"/**")
	}

	return patterns
}

// read returns the kustomizations of source, by their directories.
func read(ctx context.Context, source tree.Tree) (map[string]*Kustomization, error) {
	files, err := source.Matching(ctx, kustomizations())
	if err != nil {
		return nil, err
	}

	var (
		mu   sync.Mutex
		out  = make(map[string]*Kustomization, len(files))
		errs = make([]error, len(files))
		wg   sync.WaitGroup
	)
	for i, file := range files {
		wg.Go(func() {
			contents, err := source.Contents(ctx, file)
			if err != nil {
				errs[i] = err

				return
			}

			k, err := Parse(contents)
			if err != nil {
				errs[i] = fmt.Errorf("%s: %w", file, err)

				return
			}

			mu.Lock()
			defer mu.Unlock()

			out[path.Dir(file)] = &k
		})
	}

	wg.Wait()

	if err := errors.Join(errs...); err != nil {
		return nil, err
	}

	return out, nil
}
