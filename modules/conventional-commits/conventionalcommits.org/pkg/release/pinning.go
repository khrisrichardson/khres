// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package release

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Modules are the modules of a repository at one commit that another repository can pin.
type Modules struct {
	// Dagger are its Dagger modules, each one's name by its directory.
	Dagger map[string]string
	// Libraries are the directories of its Go modules that go get finds by their path.
	Libraries []string
}

// Pinning returns the notes' section on how another repository pins a module of repository,
// such as github.com/owner/name, at the release of version made from commit.
//
// Now are the modules the release has, and before those of previous, the release before it. The
// section names each that is no longer in its directory, with the one it moved to: a Dagger
// module keeps its name when it moves. Nothing says where a Go module went. The section is
// empty when the release has no module to pin and none went.
func Pinning(repository, version, commit, previous string, now, before Modules) string {
	const pin = "/<directory>@<commit>"

	var how []string

	if len(now.Dagger) > 0 {
		how = append(how, fmt.Sprintf("- **A Dagger module:** %#q\n", repository+pin))
	}

	if len(now.Libraries) > 0 {
		how = append(how, fmt.Sprintf("- **A Go module:** %#q, with each other Go module of this "+
			"repository that it requires, at the same commit. None below the root has a tag of "+
			"its own, so `go get` finds none of those at %s.\n", "go get "+repository+pin, version))
	}

	var parts []string

	if len(how) > 0 {
		parts = append(parts, fmt.Sprintf("This release is the commit %#q. Pin a module by its "+
			"directory and that commit:\n\n%s", commit, strings.Join(how, "")))
	}

	if rows := went(now, before); len(rows) > 0 {
		parts = append(parts, fmt.Sprintf("These are no longer where %s has them:\n\n"+
			"| Module | In %s | Now |\n| :--- | :--- | :--- |\n%s",
			previous, previous, strings.Join(rows, "")))
	}

	if len(parts) == 0 {
		return ""
	}

	return "## Pinning this release\n\n" + strings.Join(parts, "\n")
}

// went returns a table's row for each module of before that is not in its directory now, the
// Dagger modules first, by directory.
func went(now, before Modules) []string {
	at := map[string][]string{}
	for dir, name := range now.Dagger {
		at[name] = append(at[name], dir)
	}

	var rows []string

	for _, dir := range slices.Sorted(maps.Keys(before.Dagger)) {
		if _, stays := now.Dagger[dir]; stays {
			continue
		}

		name, to := before.Dagger[dir], "gone"
		// Two modules of one name do not say which of them this is.
		if dirs := at[name]; len(dirs) == 1 {
			to = "`" + dirs[0] + "`"
		}

		rows = append(rows, fmt.Sprintf("| Dagger module %#q | %#q | %s |\n", name, dir, to))
	}

	for _, dir := range slices.Sorted(slices.Values(before.Libraries)) {
		if !slices.Contains(now.Libraries, dir) {
			rows = append(rows, fmt.Sprintf("| Go module | %#q | not there |\n", dir))
		}
	}

	return rows
}
