// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package layout names where this repository keeps its projects: one per
// upstream repository, at modules/<owner>/<repo>, each with a README, and
// each Dagger module of a project at modules/<owner>/<repo>/cmd/<name>.
//
// It is this repository's own layout, which only this repository's own
// modules read; the library modules find what they need from dagger.toml and
// what each module declares.
package layout

import (
	"path"
	"strings"
)

// Modules is the directory holding the repository's projects, one per
// upstream repository: modules/<owner>/<repo>.
const Modules = "modules"

// Project returns the name of the project that p is, or is in, such as
// o/r for modules/o/r/cmd/tool, and false for a path in no project.
func Project(p string) (string, bool) {
	parts := strings.Split(path.Clean(p), "/")
	if len(parts) < 3 || parts[0] != Modules {
		return "", false
	}

	return parts[1] + "/" + parts[2], true
}

// Dir returns the directory of the project named name, such as
// modules/o/r for o/r.
func Dir(name string) string {
	return path.Join(Modules, name)
}

// Placed reports whether a module whose source is dir lies where this
// repository keeps modules: at modules/<owner>/<repo>/cmd/<name>, or in a
// .dagger directory there, as a KRM function's module is.
func Placed(dir string) bool {
	parts := strings.Split(path.Clean(dir), "/")
	if len(parts) == 6 && parts[5] == ".dagger" {
		parts = parts[:5]
	}

	return len(parts) == 5 && parts[0] == Modules && parts[3] == "cmd"
}
