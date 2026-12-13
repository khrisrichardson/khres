// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"context"
	"fmt"

	"dagger.io/dagger/core"
)

// Match is a file with lines that match a search, and those lines.
type Match struct {
	File  string
	Lines string
}

// Search returns each file of dir that a glob matches with a line pattern, a
// regular expression, matches, and its matching lines.
func Search(
	ctx context.Context, dir *core.Directory, pattern string, globs ...string,
) ([]Match, error) {
	hits, err := dir.Search(ctx, pattern, core.DirectorySearchOpts{Globs: globs})
	if err != nil {
		return nil, fmt.Errorf("search for %s: %w", pattern, err)
	}

	matches := make([]Match, 0, len(hits))
	for _, h := range hits {
		file, err := h.FilePath(ctx)
		if err != nil {
			return nil, err
		}

		lines, err := h.MatchedLines(ctx)
		if err != nil {
			return nil, err
		}

		matches = append(matches, Match{File: file, Lines: lines})
	}

	return matches, nil
}
