// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package semantic registers VersionField, the kind of part that owns a field of a YAML or JSON
// file whose value is a semantic version, so that a floor may raise it. It is apart from the
// declaration package, which every Dagger module that declares its files is built from, since
// only a module that calls it needs what compares versions.
package semantic

import (
	"fmt"
	"strings"

	"golang.org/x/mod/semver"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
)

//nolint:gochecknoinits // an owner registers its parts in init, as a database/sql driver does
func init() {
	declaration.RegisterPart(VersionField)
}

// versionField is the kind of VersionField's parts.
var versionField = declaration.FieldKind("VersionField", order)

// VersionField is declaration.Field for one whose value is a semantic version, with or without a
// v before it, which orders it, so a floor may raise it. Its owner and each floor of it declare
// it alike.
func VersionField(keys ...string) declaration.Part {
	return versionField.Part(keys...)
}

// order orders two semantic versions, of which one may leave out its last numbers when they are
// 0. It fails for one that is none, and for two of which one
// has a v before it, since what reads the field is likely to take only one of the forms.
func order(a, b string) (int, error) {
	const v = "v"

	if strings.HasPrefix(a, v) != strings.HasPrefix(b, v) {
		return 0, fmt.Errorf("%q and %q are not written alike: one has a v before it", a, b)
	}

	for _, version := range []string{a, b} {
		if !semver.IsValid(v + strings.TrimPrefix(version, v)) {
			return 0, fmt.Errorf("%q is no semantic version", version)
		}
	}

	return semver.Compare(v+strings.TrimPrefix(a, v), v+strings.TrimPrefix(b, v)), nil
}
