// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package discover

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/workspace"
	"github.com/khrisrichardson/khres/toolchains/kptdev/krm-functions-catalog/pkg/krmignore"
)

// pinLine matches a line that names a setter, the lines workspace.Pins reads.
const pinLine = `kpt-set:`

// holding reports whether pattern is the stand-in of a Discovery with Holds.
func holding(pattern string) bool {
	return slices.ContainsFunc(Discoveries, func(d Discovery) bool {
		return d.StandsIn == pattern && d.Holds != nil
	})
}

// pinLines returns what a reader of the pins holds of each of files: the
// .krmignore whole, when there is one, and of each YAML file the lines that
// name a setter, in order. workspace.Pins reads each such line alone, and
// records no line's number, so the pins those lines give are all the pins
// the files give.
func pinLines(ctx context.Context, dir *core.Directory, files []string) (map[string]string, error) {
	out := map[string]string{}

	var yamls []string

	for _, file := range files {
		if file != krmignore.File {
			out[file] = ""
			yamls = append(yamls, file)

			continue
		}

		exists, err := dir.Exists(ctx, file)
		if err != nil {
			return nil, err
		}

		if !exists {
			continue
		}

		contents, err := dir.File(file).Contents(ctx)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", file, err)
		}

		out[file] = contents
	}

	if len(yamls) == 0 {
		return out, nil
	}

	matches, err := workspace.Search(ctx, dir, pinLine, yamls...)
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
// files that the Discoveries with Holds among reads find in dir, which holds
// the workspace's files: each file's part, by its path.
func Held(
	ctx context.Context, dir *core.Directory, reads []string,
) (map[string]map[string]string, error) {
	out := map[string]map[string]string{}

	for _, d := range Discoveries {
		if d.Holds == nil || !slices.Contains(reads, d.StandsIn) {
			continue
		}

		files, err := d.Find(ctx, dir)
		if err != nil {
			return nil, err
		}

		parts, err := d.Holds(ctx, dir, files)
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
	for _, r := range f.Reads {
		if !maps.Equal(before[r], after[r]) {
			return true
		}
	}

	return false
}
