// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package wolfios

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// SBOM returns where the package name, installed at version, puts its SBOM, an
// SPDX document that names what Wolfi built it from.
func SBOM(name, version string) string {
	return "/var/lib/db/sbom/" + name + "-" + version + ".spdx.json"
}

// ErrNoSource marks an SBOM that does not say which commit of a repository its
// package was built from.
var ErrNoSource = errors.New("names no one commit it was built from")

// SourceCommit returns the commit of the GitHub repository repo, owner/name, that
// sbom, a package's SBOM, says Wolfi built the package from. It fails with
// ErrNoSource unless sbom names exactly one.
func SourceCommit(sbom []byte, repo string) (string, error) {
	var document struct {
		Packages []struct {
			Download string `json:"downloadLocation"`
		} `json:"packages"`
	}

	if err := json.Unmarshal(sbom, &document); err != nil {
		return "", fmt.Errorf("read the SBOM: %w", err)
	}

	var commits []string

	for _, p := range document.Packages {
		archive, ok := strings.CutPrefix(p.Download, "https://github.com/"+repo+"/archive/")
		if !ok {
			continue
		}

		commit := strings.TrimSuffix(archive, ".tar.gz")
		if !slices.Contains(commits, commit) {
			commits = append(commits, commit)
		}
	}

	if len(commits) != 1 || !isCommit(commits[0]) {
		return "", fmt.Errorf("the SBOM %w in %s: %q", ErrNoSource, repo, commits)
	}

	return commits[0], nil
}

// isCommit reports whether s is a full Git commit, in SHA-1.
func isCommit(s string) bool {
	const size = 40

	return len(s) == size && strings.Trim(s, "0123456789abcdef") == ""
}
