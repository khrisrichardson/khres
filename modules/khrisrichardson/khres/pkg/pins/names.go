// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package pins

import (
	"path"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/kptdev/krm-functions-catalog/pkg/setters"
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

// Followed returns the workspace file that the value on line, a line of a file
// from 1, follows, as dagger.toml for one whose setter is ${dagger.toml}, and
// false when no setter of that line names a file. Such a value is written from
// that file, so it moves when the file does.
func Followed(contents string, line int) (string, bool) {
	set := settersOn(contents, line)
	for i := range set {
		if file, ok := SetterFile(set[i].Setter); ok {
			return file, true
		}
	}

	return "", false
}

// settersOn returns the setters of line, a line of contents from 1.
func settersOn(contents string, line int) []Pin {
	at := 0

	for text := range strings.Lines(contents) {
		at++
		if at == line {
			set, _ := Parse(text)

			return set
		}
	}

	return nil
}

// Explicit reports whether setter is of one of transformers, the names of a
// workspace's explicit Transformers, which each state what the pins that name them
// move to.
func Explicit(setter string, transformers []string) bool {
	_, ok := setters.BoundTo(setter, slices.Values(transformers))

	return ok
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
