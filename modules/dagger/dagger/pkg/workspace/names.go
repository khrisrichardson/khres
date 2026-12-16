// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"path"
	"strings"
)

// SetterFile returns the workspace file setter names, such as dagger.toml in
// ${dagger.toml@digest} or schematic.yaml in ${schematic.yaml}: a file name with
// an extension, before any "@" that selects part of what is derived from it.
func SetterFile(setter string) (string, bool) {
	file, _, _ := strings.Cut(setter, "@")
	if strings.ContainsAny(file, "/:?") || path.Ext(file) == "" {
		return "", false
	}

	return file, true
}

// NamesSource reports whether setter names the source its value comes from: a
// URL, such as https://github.com/siderolabs/talos.git or, for a second policy
// on that repository, https://github.com/siderolabs/talos.git?next; or an image
// repository whose first element is its registry's host, such as
// registry.k8s.io/kube-apiserver or docker.io/alpine:tag. A setter that names
// a file of the workspace, such as dagger.toml@linux/amd64, names no source.
func NamesSource(setter string) bool {
	if _, ok := SetterFile(setter); ok {
		return false
	}

	if scheme.MatchString(setter) {
		return true
	}

	host, _, ok := strings.Cut(setter, "/")

	return ok && (strings.ContainsAny(host, ".:") || host == "localhost")
}
