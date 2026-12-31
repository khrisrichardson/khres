// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package requirements reads what a workspace's Go modules require, each as a pin the
// update policy and the lookup know.
package requirements

import (
	"context"
	"fmt"
	"path"
	"slices"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"

	gomodule "github.com/khrisrichardson/khres/modules/golang/go/pkg/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
)

// Patterns are the files Read and Pins read.
var Patterns = []string{gomodule.GoMods}

// Requirement is a module that a go.mod requires.
type Requirement struct {
	marker.Pin

	// Module is its module path. The purl does not say it: it is in lower case.
	Module string
	// Replaced is true of one that a replace directive of the go.mod reads from
	// elsewhere, as a directory of the workspace, so its version says nothing.
	Replaced bool
	// By is what the go.mod reads a replaced one from, and the zero Replacement of any other.
	By Replacement
	// Indirect is true of one that go mod tidy owns, since only other modules require it.
	Indirect bool
}

// Replacement is what a replace directive reads a module from.
type Replacement struct {
	// Module is the path of a module, or of a directory, which has no version.
	Module, Version string
	// Line is the line of the directive.
	Line int
}

// Read returns the direct requirements of each go.mod of source outside a vendor
// directory, in order. They are the ones a lookup asks about.
func Read(ctx context.Context, source tree.Tree) ([]Requirement, error) {
	all, err := All(ctx, source)

	return slices.DeleteFunc(all, func(r Requirement) bool { return r.Indirect }), err
}

// All returns what Read does, and the indirect requirements too.
func All(ctx context.Context, source tree.Tree) ([]Requirement, error) {
	mods, err := gomodule.GoModulesIn(ctx, source)
	if err != nil {
		return nil, err
	}

	var all []Requirement

	for i := range mods {
		file := path.Join(mods[i].Path, "go.mod")

		contents, err := source.Contents(ctx, file)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", file, err)
		}

		of, err := in(file, contents)
		if err != nil {
			return nil, err
		}

		all = append(all, of...)
	}

	return all, nil
}

// Pins returns the requirements of source, all but the replaced ones, as pins that a rule of
// the update policy may name. A fix for a vulnerability raises an indirect one too, and
// follows its rule.
func Pins(ctx context.Context, source tree.Tree) ([]marker.Pin, error) {
	all, err := All(ctx, source)
	if err != nil {
		return nil, err
	}

	var pins []marker.Pin

	for i := range all {
		if !all[i].Replaced {
			pins = append(pins, all[i].Pin)
		}
	}

	return pins, nil
}

// in returns the requirements of file, a go.mod that holds contents.
func in(file, contents string) ([]Requirement, error) {
	mod, err := modfile.Parse(file, []byte(contents), nil)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", file, err)
	}

	all := make([]Requirement, 0, len(mod.Require))

	for _, r := range mod.Require {
		written := "pkg:golang/" + r.Mod.Path

		purl, err := marker.Canonical(written)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}

		by := replacementOf(mod.Replace, r.Mod)

		all = append(all, Requirement{
			File: file, Line: r.Syntax.Start.Line, Symbol: r.Mod.Path, Written: written, Purl: purl,
			Version:  r.Mod.Version,
			Module:   r.Mod.Path,
			Indirect: r.Indirect,
			Replaced: by != Replacement{},
			By:       by,
		})
	}

	return all, nil
}

// replacementOf returns what replaces, the directives of a go.mod, read required from, or the
// zero Replacement for none. As in Go, one that names the version goes before one for all.
func replacementOf(replaces []*modfile.Replace, required module.Version) Replacement {
	var by Replacement

	for _, r := range replaces {
		if r.Old == required || r.Old.Path == required.Path && r.Old.Version == "" && by.Line == 0 {
			by = Replacement{Module: r.New.Path, Version: r.New.Version, Line: r.Syntax.Start.Line}
		}
	}

	return by
}
