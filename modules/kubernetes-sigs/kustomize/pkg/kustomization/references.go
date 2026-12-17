// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package kustomization

import (
	"context"
	"fmt"
	"path"
	"slices"
	"sync"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/discovery"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/tree"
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
	files, err := source.Matching(ctx, kustomizations())
	if err != nil {
		return nil, err
	}

	var (
		mu   sync.Mutex
		out  []string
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

			own := path.Dir(file)

			patterns := []string{own + "/**"}
			for _, p := range k.Named(own) {
				patterns = append(patterns, p, p+"/**")
			}

			mu.Lock()
			defer mu.Unlock()

			out = append(out, patterns...)
		})
	}

	wg.Wait()

	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}

	slices.Sort(out)

	return slices.Compact(out), nil
}
