// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"context"
	"fmt"
	"path"
	"slices"
	"sync"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/kustomization"
	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/pintransformers"
)

// A Discovery stands, among the patterns a Files reads, for files no pattern
// can name ahead of time, since other files name them: it finds them by
// reading those.
type Discovery struct {
	// StandsIn is the pattern of a Files' Reads the files found replace.
	StandsIn string
	// From are the patterns of the files Find reads.
	From []string
	// Find returns the patterns of the files found in dir, which holds at
	// least the files From names.
	Find func(ctx context.Context, dir *core.Directory) ([]string, error)
}

// KustomizeReferences stands, among the patterns a Files reads, for what the
// workspace's kustomizations build from, which kustomize reads and
// kustomizedFiles finds: each kustomization's directory, and the files and
// directories it names.
const KustomizeReferences = "kustomize:references"

// PinTransformers are the patterns of the files finding and building the
// workspace's pin transformers reads: pintransformers.Reads, and what their
// Go packages embed.
var PinTransformers = slices.Concat(pintransformers.Reads, []string{GoEmbeds})

// Discoveries are the files a Files may read that are found, not named.
var Discoveries = []Discovery{
	{StandsIn: GoEmbeds, From: []string{GoSources}, Find: Embedded},
	{StandsIn: KustomizeReferences, From: kustomizations(), Find: kustomizedFiles},
}

// kustomizations returns the patterns of every kustomization of the workspace.
func kustomizations() []string {
	out := make([]string, 0, len(kustomization.Files))
	for _, name := range kustomization.Files {
		out = append(out, "**/"+name)
	}
	return out
}

// kustomizedFiles returns the patterns of what the kustomizations of dir build
// from: each one's directory, and each file or directory it names, as itself
// and as everything below it.
func kustomizedFiles(ctx context.Context, dir *core.Directory) ([]string, error) {
	files, err := Matching(ctx, dir, kustomizations())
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
			contents, err := dir.File(file).Contents(ctx)
			if err != nil {
				errs[i] = fmt.Errorf("read %s: %w", file, err)
				return
			}
			k, err := kustomization.Parse(contents)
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

// Discover returns, by the pattern each stands in for, the files that the
// Discoveries among reads find in dir, which holds the workspace's files.
func Discover(
	ctx context.Context, dir *core.Directory, reads []string,
) (map[string][]string, error) {
	found := map[string][]string{}
	for _, d := range Discoveries {
		if !slices.Contains(reads, d.StandsIn) {
			continue
		}
		patterns, err := d.Find(ctx, dir)
		if err != nil {
			return nil, err
		}
		found[d.StandsIn] = patterns
	}
	return found, nil
}

// WithDiscovered returns f with each pattern it reads that found holds
// replaced by what found holds for it, as Discover returns it, and by the
// patterns of the files its Discovery reads to find them: a change to those,
// such as a kustomization removed, changes what is found.
func (f Files) WithDiscovered(found map[string][]string) Files {
	reads := make([]string, 0, len(f.Reads))
	for _, r := range f.Reads {
		patterns, ok := found[r]
		if !ok {
			reads = append(reads, r)
			continue
		}
		reads = append(reads, patterns...)
		for _, d := range Discoveries {
			if d.StandsIn == r {
				reads = append(reads, d.From...)
			}
		}
	}
	slices.Sort(reads)
	f.Reads = slices.Compact(reads)
	return f
}

// Resolved returns the files of ws that f reads or writes, as Source does,
// with what each Discovery it reads finds in place of its stand-in.
func (f Files) Resolved(ctx context.Context, ws *core.Workspace) (*core.Directory, error) {
	found := map[string][]string{}
	for _, d := range Discoveries {
		if !slices.Contains(f.Reads, d.StandsIn) {
			continue
		}
		patterns, err := d.Find(ctx, Files{Reads: d.From}.Source(ws))
		if err != nil {
			return nil, err
		}
		found[d.StandsIn] = patterns
	}
	if len(found) == 0 {
		return f.Source(ws), nil
	}
	return f.WithDiscovered(found).Source(ws), nil
}
