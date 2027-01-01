// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"errors"
	"fmt"
	"go/token"
	"maps"
	"net/url"
	"reflect"
	"runtime"
	"slices"
	"strings"
)

// A PartKey names a Part constructor as a declaration calls it: by the import
// path of its package and its name.
type PartKey struct {
	ImportPath, Name string
}

// String returns the key as Go names the function, path.Name.
func (k PartKey) String() string {
	return k.ImportPath + "." + k.Name
}

// engineParts are the Part constructors the engine registers itself: those of
// the formats it reads. Each other kind goes to the package that owns its
// format, which registers it.
var engineParts = []any{
	Regions, LineCommentRegions, Field, IntegerField, Layout, TOMLKeys, Cleanup, Seed,
}

// partType is the type every Part constructor returns.
var partType = reflect.TypeFor[Part]()

// parts holds each registered Part constructor by its key, and refusedParts
// the error of each registration RegisterPart refused.
var parts, refusedParts = func() (map[PartKey]reflect.Value, []error) {
	r := map[PartKey]reflect.Value{}

	var errs []error

	for _, c := range engineParts {
		if err := addPart(r, c); err != nil {
			errs = append(errs, err)
		}
	}

	return r, errs
}()

// RegisterPart makes constructor a Part constructor a declaration may call,
// by the import path of its package and its name, which it is registered by.
// The package that owns a kind of part registers its constructors from its
// init, as a database/sql driver registers itself, so a process that reads a
// declaration calling one imports the owner and so has it. It refuses what
// is not an exported function of a package, one that takes anything but
// strings or returns anything but a Part, and one already registered; an
// init returns no error, so RefusedParts reports each it refused.
func RegisterPart(constructor any) {
	if err := addPart(parts, constructor); err != nil {
		refusedParts = append(refusedParts, err)
	}
}

// addPart adds constructor to r, or returns why RegisterPart refuses it.
func addPart(r map[PartKey]reflect.Value, constructor any) error {
	fn := reflect.ValueOf(constructor)
	if fn.Kind() != reflect.Func || fn.IsNil() {
		return fmt.Errorf("declaration: a Part constructor is a function, not %T", constructor)
	}

	key, ok := funcKey(fn)
	if !ok {
		return fmt.Errorf("declaration: %s is no exported function of a package",
			runtime.FuncForPC(fn.Pointer()).Name())
	}

	t := fn.Type()
	if t.NumOut() != 1 || t.Out(0) != partType {
		return fmt.Errorf("declaration: %s returns no Part alone", key)
	}

	for i := range t.NumIn() {
		in := t.In(i)
		if t.IsVariadic() && i == t.NumIn()-1 {
			in = in.Elem()
		}

		if in.Kind() != reflect.String {
			return fmt.Errorf("declaration: %s takes a %s, not only strings", key, t.In(i))
		}
	}

	if _, ok := r[key]; ok {
		return fmt.Errorf("declaration: %s is registered twice", key)
	}

	r[key] = fn

	return nil
}

// funcKey returns the key of fn, a function of a package, from the name Go's
// runtime gives it: its package's import path, with each byte the linker
// escapes escaped, a dot and its name. A closure, a method or an instance of
// a generic function has a name no exported identifier is, and has no key.
func funcKey(fn reflect.Value) (PartKey, bool) {
	f := runtime.FuncForPC(fn.Pointer())
	if f == nil {
		return PartKey{}, false
	}

	full := f.Name()
	slash := strings.LastIndex(full, "/")

	dot := strings.Index(full[slash+1:], ".")
	if dot < 0 {
		return PartKey{}, false
	}

	escaped, name := full[:slash+1+dot], full[slash+1+dot+1:]

	importPath, err := url.PathUnescape(escaped)
	if err != nil || !token.IsIdentifier(name) || !token.IsExported(name) {
		return PartKey{}, false
	}

	return PartKey{ImportPath: importPath, Name: name}, true
}

// RegisteredPart returns the Part constructor registered by key, which a
// declaration calls, and whether one is.
func RegisteredPart(key PartKey) (reflect.Value, bool) {
	fn, ok := parts[key]

	return fn, ok
}

// RegisteredParts returns the key of each registered Part constructor, sorted.
func RegisteredParts() []PartKey {
	return slices.SortedFunc(maps.Keys(parts), func(a, b PartKey) int {
		return strings.Compare(a.String(), b.String())
	})
}

// RefusedParts returns an error naming each registration RegisterPart
// refused, or nil when it refused none.
func RefusedParts() error {
	return errors.Join(refusedParts...)
}
