// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package declaration

import (
	"reflect"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
)

// The Part constructors of this package are registered by its own import
// path, which a declaration calls them by.
//
//nolint:gochecknoinits // an owner registers its parts in init, as a database/sql driver does
func init() {
	for _, constructor := range []any{
		Regions, LineCommentRegions, Field, IntegerField, Layout, TOMLKeys, Cleanup, Seed,
	} {
		model.RegisterPart(constructor)
	}
}

// Regions is the text of each region named names, or of every region without
// names: what lies between the HTML comments that mark its BEGIN and END, the
// markers included.
func Regions(names ...string) Part {
	return model.Regions(names...)
}

// LineCommentRegions is the text of each region named names, or of every
// region without names, as Regions is, in a file whose comments are lines
// that start with prefix: its markers are the lines prefix BEGIN name and
// prefix END name, such as # BEGIN name. The declaring generator names the
// prefix, since a file's comment syntax is its format's.
func LineCommentRegions(prefix string, names ...string) Part {
	return model.LineCommentRegions(prefix, names...)
}

// Field is the value of the field at keys in each YAML document, which may be
// a block of several lines.
func Field(keys ...string) Part {
	return model.Field(keys...)
}

// IntegerField is Field for one whose value is an integer, which orders it, so a floor may
// raise it. Its owner and each floor of it declare it alike.
func IntegerField(keys ...string) Part {
	return model.IntegerField(keys...)
}

// FieldKind returns a kind of part called name that owns a field as Field does, and whose values
// order orders, as model.FieldKind does.
func FieldKind(name string, order func(a, b string) (int, error)) *PartKind {
	return model.FieldKind(name, order)
}

// Layout is everything of a file that no other output owns: what a formatter
// writes, and the weakest claim, which yields to every other.
func Layout() Part {
	return model.Layout()
}

// TOMLKeys is the values of the TOML keys at paths, each a dotted key in which
// an asterisk stands for any one element, such as `modules.*.source`.
func TOMLKeys(paths ...string) Part {
	return model.TOMLKeys(paths...)
}

// Cleanup is the removal of a file that no owner writes any longer, such as a
// client directory dagger.toml no longer records.
func Cleanup() Part {
	return model.Cleanup()
}

// Seed is the creation of a file that is not there, such as a new module's
// go.mod, which its owners keep from then on.
func Seed() Part {
	return model.Seed()
}

// A PartKey names a Part constructor as a declaration calls it: by the import
// path of its package and its name.
type PartKey = model.PartKey

// RegisterPart makes constructor a Part constructor a declaration may call,
// by the import path of its package and its name, as model.RegisterPart
// does.
func RegisterPart(constructor any) {
	model.RegisterPart(constructor)
}

// RegisteredPart returns the Part constructor registered by key, which a
// declaration calls, and whether one is.
func RegisteredPart(key PartKey) (reflect.Value, bool) {
	return model.RegisteredPart(key)
}

// RefusedParts returns an error naming each registration RegisterPart
// refused, or nil when it refused none.
func RefusedParts() error {
	return model.RefusedParts()
}
