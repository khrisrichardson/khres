// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package module tells which Dagger module a package is.
package module

import (
	"go/types"
	"strings"
)

// prefix begins the Go module path of every Dagger module.
const prefix = "dagger/"

// Name returns the name of the Dagger module pkg is, and whether it is one: a main
// package, at dagger/<name>, that imports its generated dagger/<name>/internal/dagger.
func Name(pkg *types.Package) (string, bool) {
	name, ok := strings.CutPrefix(pkg.Path(), prefix)
	if !ok || pkg.Name() != "main" {
		return "", false
	}

	for _, imp := range pkg.Imports() {
		if imp.Path() == pkg.Path()+"/internal/dagger" {
			return name, true
		}
	}

	return "", false
}
