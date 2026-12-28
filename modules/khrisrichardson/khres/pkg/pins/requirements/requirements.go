// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package requirements reads the direct requirements of a workspace's Go modules, each as
// a pin the update policy and the lookup know.
package requirements

import (
	"context"
	"fmt"
	"path"
	"slices"

	"golang.org/x/mod/modfile"

	gomodule "github.com/khrisrichardson/khres/modules/golang/go/pkg/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
)

// Patterns are the files Read and Pins read.
var Patterns = []string{gomodule.GoMods}

// Requirement is a module that a go.mod requires directly.
type Requirement struct {
	marker.Pin

	// Module is its module path. The purl does not say it: it is in lower case.
	Module string
	// Replaced is true of one that a replace directive of the go.mod reads from
	// elsewhere, as a directory of the workspace, so its version says nothing.
	Replaced bool
}

// Read returns the direct requirements of each go.mod of source outside a vendor
// directory, in order.
func Read(ctx context.Context, source tree.Tree) ([]Requirement, error) {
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

// Pins returns the direct requirements of source that a lookup asks about, which are all
// but the replaced ones, as pins that a rule of the update policy may name.
func Pins(ctx context.Context, source tree.Tree) ([]marker.Pin, error) {
	all, err := Read(ctx, source)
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

// in returns the direct requirements of file, a go.mod that holds contents.
func in(file, contents string) ([]Requirement, error) {
	mod, err := modfile.Parse(file, []byte(contents), nil)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", file, err)
	}

	var direct []Requirement

	for _, r := range mod.Require {
		if r.Indirect {
			continue
		}

		written := "pkg:golang/" + r.Mod.Path

		purl, err := marker.Canonical(written)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}

		direct = append(direct, Requirement{
			File: file, Line: r.Syntax.Start.Line, Symbol: r.Mod.Path, Written: written, Purl: purl,
			Version: r.Mod.Version,
			Module:  r.Mod.Path,
			Replaced: slices.ContainsFunc(mod.Replace, func(by *modfile.Replace) bool {
				return by.Old.Path == r.Mod.Path &&
					(by.Old.Version == "" || by.Old.Version == r.Mod.Version)
			}),
		})
	}

	return direct, nil
}
