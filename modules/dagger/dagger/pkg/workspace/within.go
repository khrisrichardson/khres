// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"path"
	"strings"
)

// Within reports whether file is dir or inside it; every path is inside ".",
// the workspace root.
func Within(file, dir string) bool {
	return dir == "." || file == dir || strings.HasPrefix(file, dir+"/")
}

// Below returns pattern, a pattern from the workspace's root, rooted at dir.
func Below(dir, pattern string) string {
	if dir == "." {
		return pattern
	}

	return path.Join(dir, pattern)
}
