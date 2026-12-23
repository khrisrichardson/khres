// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package sources names where what a module runs with comes from, each source by
// its Package URL (purl, ECMA-427) and no version: a Wolfi, npm or crates.io
// package, a GitHub repository, an image, or a file a URL downloads. Each kind
// has one function, so every reader names a source the same way.
package sources

import (
	"fmt"
	"path"
	"strings"

	packageurl "github.com/package-url/packageurl-go"
)

// Wolfi returns the purl of the Wolfi package named name.
func Wolfi(name string) string {
	return packageurl.NewPackageURL(packageurl.TypeApk, "wolfi", name, "", nil, "").ToString()
}

// Npm returns the purl of the npm package named name, scoped, as @scope/name,
// or not.
func Npm(name string) string {
	scope, bare, scoped := strings.Cut(name, "/")
	if !scoped {
		scope, bare = "", name
	}

	return packageurl.NewPackageURL(packageurl.TypeNPM, scope, bare, "", nil, "").ToString()
}

// Cargo returns the purl of the crates.io crate named name.
func Cargo(name string) string {
	return packageurl.NewPackageURL(packageurl.TypeCargo, "", name, "", nil, "").ToString()
}

// GitHub returns the purl of the GitHub repository owner/name: the source of
// its tags, commits and releases alike.
func GitHub(owner, name string) string {
	return packageurl.NewPackageURL(packageurl.TypeGithub, owner, name, "", nil, "").ToString()
}

// Repository returns the purl of the repository repo, a host and a path, as
// github.com/owner/name. It fails for a host purl has no type for.
func Repository(repo string) (string, error) {
	host, rest, _ := strings.Cut(repo, "/")
	owner, name, ok := strings.Cut(rest, "/")

	if host != "github.com" || !ok || owner == "" || name == "" || strings.Contains(name, "/") {
		return "", fmt.Errorf("repository %q: want github.com/<owner>/<name>", repo)
	}

	return GitHub(owner, name), nil
}

// Image returns the purl of the container image repository ref, its
// registry's host and its path, as ghcr.io/siderolabs/talos.
func Image(ref string) string {
	qualifiers := packageurl.QualifiersFromMap(map[string]string{"repository_url": ref})

	return packageurl.NewPackageURL(packageurl.TypeOCI, "", path.Base(ref), "", qualifiers, "").
		ToString()
}

// Download returns the purl of the file a URL downloads, which no package
// ecosystem names: a generic purl named by the file, with the URL.
func Download(url string) string {
	qualifiers := packageurl.QualifiersFromMap(map[string]string{"download_url": url})

	return packageurl.NewPackageURL(packageurl.TypeGeneric, "", path.Base(url), "", qualifiers, "").
		ToString()
}
