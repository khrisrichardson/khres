// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package discovery

import (
	"context"
	"maps"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/tree"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/workspace"
	"github.com/khrisrichardson/khres/modules/kptdev/krm-functions-catalog/pkg/krmignore"
	"github.com/khrisrichardson/khres/modules/kptdev/krm-functions-catalog/pkg/setters"
)

// holding reports whether pattern is the stand-in of a Discovery with Holds.
func holding(pattern string) bool {
	d, ok := registry[pattern]

	return ok && d.Holds != nil
}

// pinLines returns what a reader of the pins holds of each of files: the
// .krmignore whole, when there is one, and of each YAML file the lines that
// name a setter, in order. workspace.Pins reads each such line alone, and
// records no line's number, so the pins those lines give are all the pins
// the files give.
func pinLines(ctx context.Context, source tree.Tree, files []string) (map[string]string, error) {
	out := map[string]string{}

	var yamls []string

	for _, file := range files {
		if file != krmignore.File {
			out[file] = ""
			yamls = append(yamls, file)

			continue
		}

		exists, err := source.Exists(ctx, file)
		if err != nil {
			return nil, err
		}

		if !exists {
			continue
		}

		contents, err := source.Contents(ctx, file)
		if err != nil {
			return nil, err
		}

		out[file] = contents
	}

	if len(yamls) == 0 {
		return out, nil
	}

	matches, err := source.Search(ctx, setters.Default.Search(), yamls)
	if err != nil {
		return nil, err
	}

	for _, m := range matches {
		lines := m.Lines
		if !strings.HasSuffix(lines, "\n") {
			lines += "\n"
		}

		out[m.File] += lines
	}

	return out, nil
}

// Held returns, by the pattern each stands in for, what a reader holds of the
// files that the Discoveries with Holds among reads find in source, which holds
// the workspace's files: each file's part, by its path.
func Held(
	ctx context.Context, source tree.Tree, reads []string,
) (map[string]map[string]string, error) {
	out := map[string]map[string]string{}

	for _, d := range Registered() {
		if d.Holds == nil || !slices.Contains(reads, d.StandsIn) {
			continue
		}

		files, err := d.Find(ctx, source)
		if err != nil {
			return nil, err
		}

		parts, err := d.Holds(ctx, source, files)
		if err != nil {
			return nil, err
		}

		out[d.StandsIn] = parts
	}

	return out, nil
}

// Reheld reports whether a reader of f holds something different in before
// than in after, each as Held returns it for one tree: a file found or no
// longer found, or a part it holds that changed.
func Reheld(f workspace.Files, before, after map[string]map[string]string) bool {
	for _, r := range f.Inputs {
		if !maps.Equal(before[r], after[r]) {
			return true
		}
	}

	return false
}
