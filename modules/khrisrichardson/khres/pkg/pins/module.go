// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package pins

import (
	"context"
	"fmt"
	"path"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
)

// MarkedIn returns the pins Marked does of the files directly in dir, a directory
// of source, such as a module's own: not those of the directories below it. It
// fails where one of those files has a marker or a setter that Marked fails for,
// and reads no other file. It reads no update policy either: a pin that names a mirror is of
// that mirror here, where what is pinned is installed from.
func MarkedIn(ctx context.Context, source tree.Tree, dir string) ([]marker.Pin, error) {
	own := tree.Files{}

	for _, pattern := range MarkedPatterns {
		// The .krmignore is the root's.
		if below, ok := strings.CutPrefix(pattern, "**/"); ok {
			pattern = path.Join(dir, below)
		}

		files, err := source.Glob(ctx, pattern)
		if err != nil {
			return nil, fmt.Errorf("find the pins of %s: %w", dir, err)
		}

		for _, file := range files {
			if own[file], err = source.Contents(ctx, file); err != nil {
				return nil, fmt.Errorf("read %s: %w", file, err)
			}
		}
	}

	return Marked(ctx, own)
}
