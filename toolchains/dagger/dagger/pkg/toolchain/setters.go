// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package toolchain

// AssetSetter returns the setter of the tag and digest of the asset name of the
// latest release of repo, owner/name, as a release install pins it. The setter
// is in the form the cli/cli transformer claims and writes, so that
// transformer keeps the pin current.
func AssetSetter(repo, name string) string {
	return "https://github.com/" + repo + "/releases/latest/download/" + name
}

// SourceSetter returns the setter of the tag of the Git repository at URL repo,
// and with ?ref/hash/string of the commit it names, as a source install pins
// them. The setter is in the form the git/git transformer claims and writes,
// so that transformer keeps the pin current.
func SourceSetter(repo string) string {
	return repo + ".git"
}

// NpmSetter returns the setter of the version of the npm package name, scoped
// or not, as an npm install pins it. The setter is in the form the npm/cli
// transformer claims and writes, so that transformer keeps the pin current.
func NpmSetter(name string) string {
	return "https://www.npmjs.com/package/" + name
}
