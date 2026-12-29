// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package requirements

import (
	"slices"
	"strings"
)

// RequiredBy returns the modules, each path@version, that graph, the output of go mod
// graph, says require module at version, in order and without the main module, which has
// no version.
func RequiredBy(graph, module, version string) []string {
	var by []string

	for line := range strings.Lines(graph) {
		from, to, _ := strings.Cut(strings.TrimSpace(line), " ")
		if to == module+"@"+version && strings.Contains(from, "@") {
			by = append(by, from)
		}
	}

	slices.Sort(by)

	return slices.Compact(by)
}
