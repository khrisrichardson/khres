// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package toolchain

import (
	"regexp"
	"strconv"
	"strings"
)

// commitPrefix matches {commit:N} in a file a source build writes.
var commitPrefix = regexp.MustCompile(`\{commit:(\d+)\}`)

// SourceFile returns contents, a file a source build writes before it builds,
// with {tag} as the tag the build is of, {commit} as the commit that tag
// names, and {commit:N} as the commit's first N characters, as git describe
// --abbrev=N writes it.
func SourceFile(contents, tag, commit string) string {
	contents = commitPrefix.ReplaceAllStringFunc(contents, func(m string) string {
		n, err := strconv.Atoi(commitPrefix.FindStringSubmatch(m)[1])
		if err != nil || n >= len(commit) {
			return commit
		}

		return commit[:n]
	})

	return strings.NewReplacer("{tag}", tag, "{commit}", commit).Replace(contents)
}
