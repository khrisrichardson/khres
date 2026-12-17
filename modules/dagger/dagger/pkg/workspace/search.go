// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"context"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/tree"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/tree/directory"
)

// Match is a line of a file that a search matches.
type Match = tree.Match

// Search returns each line of the files of dir that a glob matches that a line
// pattern, a regular expression, matches, as tree.Tree's Search does.
func Search(
	ctx context.Context, dir *core.Directory, pattern string, globs ...string,
) ([]Match, error) {
	return directory.Tree{Directory: dir}.Search(ctx, pattern, globs)
}
