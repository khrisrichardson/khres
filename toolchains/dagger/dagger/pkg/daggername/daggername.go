// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package daggername derives the names Dagger gives a module's parts from the
// module's own name.
//
// It is its own package, apart from workspace, so only a module that derives
// a name requires the case-conversion library Dagger derives it with.
package daggername

import "github.com/iancoleman/strcase"

// MainObject returns the name of the main object of the Dagger module named
// name: its name in Pascal case, as my-module gives MyModule. It
// derives the name with strcase.ToCamel, as the Dagger engine derives an
// object's GraphQL name, so it agrees with Dagger on digits and every other
// separator too.
func MainObject(name string) string {
	return strcase.ToCamel(name)
}
