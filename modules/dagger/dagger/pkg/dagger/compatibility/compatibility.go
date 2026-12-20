// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package compatibility compares the interfaces of a workspace's Dagger modules, as
// Dagger's type definitions give them, and reports each change a caller of the
// older interface could break on: a removed or renamed module, object,
// function, field, argument or enum value; a changed argument, field or return
// type; an optional argument made required, or a new required argument; a
// changed default.
//
// A change is classed as GraphQL schema checkers class one, since a module's
// interface is served as GraphQL: an argument may become optional and a result
// non-null, but not the other way round. Unlike them, a changed default is a
// break, unless a setter wrote it: Compare asks its caller which defaults a
// setter moved.
//
// It rests on the standard library alone: its caller reads the interfaces,
// as Dagger's type definitions give them.
package compatibility

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// Module is the interface of one of a workspace's Dagger modules.
type Module struct {
	// Name is the module's name, and Dir its directory in the workspace.
	Name, Dir string
	// Objects are its objects and its interfaces, by name.
	Objects []Object
	// Enums are its enumerations, by name.
	Enums []Enum
}

// Object is an object or interface a module serves.
type Object struct {
	Name string
	// Constructor is the function that makes the object, or nil.
	Constructor *Function
	Functions   []Function
	Fields      []Field
}

// Function is a function of an object.
type Function struct {
	Name    string
	Returns Type
	Args    []Arg
}

// Arg is an argument of a function.
type Arg struct {
	Name string
	Type Type
	// Default is the argument's default, as Dagger records it: its value as
	// JSON, the path or address it is loaded from, or "" for none.
	Default string
}

// Field is a field of an object.
type Field struct {
	Name string
	Type Type
}

// Type is a type a function takes or returns: its name, lists written
// [Element], each optional element without the ! of one that is not, and
// whether it may be null.
type Type struct {
	Name     string
	Optional bool
}

// Enum is an enumeration a module serves, with the names of its values.
type Enum struct {
	Name    string
	Members []string
}

// injected is the type of an argument Dagger fills itself, which no caller
// passes: the caller's workspace.
const injected = "Workspace"

// A Break is a change to a module's interface that a caller of the older one
// could break on.
type Break struct {
	// Module is the module's name.
	Module string
	// Path names the part that changed, as Object.function(argument).
	Path string
	// Change says what changed.
	Change string
}

// String returns the break as one line: the module, the path and the change.
func (b Break) String() string {
	if b.Path == "" {
		return b.Module + ": " + b.Change
	}

	return b.Module + ": " + b.Path + ": " + b.Change
}

// SetterMoved reports whether the change of a default of the module in dir
// from was to is the move of a pin: whether setters wrote the change. A
// setter's value moves with every upgrade, so a default it writes is no
// promise.
type SetterMoved func(dir, was, is string) bool

// Compare returns each change from base to head, the interfaces of a
// workspace's modules at two commits, that a caller of base could break on,
// sorted by module and path. A default a setter moved, as moved says, is not
// one; moved is asked only of a default that changed.
func Compare(base, head []Module, moved SetterMoved) []Break {
	var breaks []Break

	heads := byName(head, func(m Module) string { return m.Name })

	for _, b := range base {
		h, ok := heads[b.Name]
		if !ok {
			breaks = append(breaks, Break{Module: b.Name, Change: "the module was removed"})

			continue
		}

		c := comparison{module: b.Name, moved: func(was, is string) bool {
			return moved != nil && moved(h.Dir, was, is)
		}}
		c.parts(&b, &h)
		breaks = append(breaks, c.breaks...)
	}

	slices.SortFunc(breaks, func(a, b Break) int {
		return cmp.Or(
			strings.Compare(a.Module, b.Module),
			strings.Compare(a.Path, b.Path),
			strings.Compare(a.Change, b.Change),
		)
	})

	return breaks
}

// comparison collects the breaks of one module.
type comparison struct {
	module string
	moved  func(was, is string) bool
	breaks []Break
}

// addf records a break at path, its change formatted as fmt.Sprintf formats one.
func (c *comparison) addf(path, format string, args ...any) {
	c.breaks = append(c.breaks, Break{
		Module: c.module, Path: path, Change: fmt.Sprintf(format, args...),
	})
}

// parts compares the objects and enums of a module.
func (c *comparison) parts(base, head *Module) {
	objects := byName(head.Objects, func(o Object) string { return o.Name })
	for i := range base.Objects {
		b := &base.Objects[i]

		h, ok := objects[b.Name]
		if !ok {
			c.addf(b.Name, "the object was removed")

			continue
		}

		c.object(b, &h)
	}

	enums := byName(head.Enums, func(e Enum) string { return e.Name })
	for _, b := range base.Enums {
		h, ok := enums[b.Name]
		if !ok {
			c.addf(b.Name, "the enum was removed")

			continue
		}

		for _, m := range b.Members {
			if !slices.Contains(h.Members, m) {
				c.addf(b.Name+"."+m, "the enum value was removed")
			}
		}
	}
}

// object compares an object: its constructor, functions and fields.
func (c *comparison) object(base, head *Object) {
	if base.Constructor != nil {
		if head.Constructor == nil {
			c.addf(base.Name, "the constructor was removed")
		} else {
			c.function(base.Name, base.Constructor, head.Constructor)
		}
	}

	functions := byName(head.Functions, func(f Function) string { return f.Name })
	for i := range base.Functions {
		b := &base.Functions[i]
		path := base.Name + "." + b.Name

		h, ok := functions[b.Name]
		if !ok {
			c.addf(path, "the function was removed")

			continue
		}

		c.function(path, b, &h)
	}

	fields := byName(head.Fields, func(f Field) string { return f.Name })
	for _, b := range base.Fields {
		path := base.Name + "." + b.Name

		h, ok := fields[b.Name]
		if !ok {
			c.addf(path, "the field was removed")

			continue
		}

		c.result(path, b.Type, h.Type)
	}
}

// function compares a function: its result, and its arguments as a caller
// passes them.
func (c *comparison) function(path string, base, head *Function) {
	c.result(path, base.Returns, head.Returns)

	args := byName(head.Args, func(a Arg) string { return a.Name })
	for _, b := range base.Args {
		h, ok := args[b.Name]
		if !ok {
			if b.Type.Name != injected {
				c.addf(path+"("+b.Name+")", "the argument was removed")
			}

			continue
		}

		c.arg(path+"("+b.Name+")", &b, &h)
	}

	olds := byName(base.Args, func(a Arg) string { return a.Name })
	for _, h := range head.Args {
		if _, ok := olds[h.Name]; !ok && !h.Type.Optional && h.Type.Name != injected {
			c.addf(path+"("+h.Name+")", "a required argument was added")
		}
	}
}

// result compares a function's result or a field's type: it may become
// non-null, but not nullable, or another type.
func (c *comparison) result(path string, base, head Type) {
	switch {
	case base.Name != head.Name:
		c.addf(path, "the type %s became %s", base.Name, head.Name)
	case !base.Optional && head.Optional:
		c.addf(path, "the type %s became nullable", base.Name)
	}
}

// arg compares an argument: it may become optional, but not required, or
// another type, and its default may move only as a setter moves it.
func (c *comparison) arg(path string, base, head *Arg) {
	switch {
	case base.Type.Name != head.Type.Name:
		c.addf(path, "the type %s became %s", base.Type.Name, head.Type.Name)
	case base.Type.Optional && !head.Type.Optional:
		c.addf(path, "the argument became required")
	}

	if base.Default != head.Default && !c.moved(base.Default, head.Default) {
		c.addf(path, "the default %s became %s", orNone(base.Default), orNone(head.Default))
	}
}

// orNone returns value, or "none" for no value.
func orNone(value string) string {
	if value == "" {
		return "none"
	}

	return value
}

// byName returns items by the name key gives each.
func byName[T any](items []T, key func(T) string) map[string]T {
	out := make(map[string]T, len(items))
	for _, item := range items {
		out[key(item)] = item
	}

	return out
}
