// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"dagger.io/dagger/core"
)

// Matching returns the files of source that patterns match, which the engine
// matches.
func Matching(ctx context.Context, source *core.Directory, patterns []string) ([]string, error) {
	entries, err := source.Filter(core.DirectoryFilterOpts{Include: patterns}).Glob(ctx, "**")
	if err != nil {
		return nil, fmt.Errorf("find %v: %w", patterns, err)
	}

	return slices.DeleteFunc(entries, func(e string) bool { return strings.HasSuffix(e, "/") }), nil
}
