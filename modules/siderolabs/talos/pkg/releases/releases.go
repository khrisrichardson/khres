// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package releases finds the Talos releases a workspace pins, in YAML and Go.
//
// A YAML pin is read by its setter, since a value that names a cluster's Talos may
// have no marker, as an Image Factory installer whose schematic a file decides. A
// pin with no setter, as a Go constant, is read by its marker.
package releases

import (
	"context"

	packageurl "github.com/package-url/packageurl-go"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	"github.com/khrisrichardson/khres/modules/siderolabs/talos/pkg/compat"
)

// Files stands, among the patterns a declaration.Files reads, for what Read reads.
const Files = khrespins.MarkedFiles

// Pin is a pinned version, and what it is of.
type Pin struct {
	// File is the file that holds it, and Name its name there: a YAML value's key, or
	// a Go constant.
	File, Name string
	// Source is the setter that writes it, or would, as compat.Releases takes it. It
	// is empty for a pin with no setter that names no Talos.
	Source string
	// Version is the version, without the digest or the commit that fixes it.
	Version string
}

// Read returns the pins of source: those of its setters, then those that only a
// marker names.
func Read(ctx context.Context, source tree.Tree) ([]Pin, error) {
	set, err := khrespins.Read(ctx, source)
	if err != nil {
		return nil, err
	}

	alone, err := khrespins.MarkedAlone(ctx, source)
	if err != nil {
		return nil, err
	}

	all := make([]Pin, 0, len(set)+len(alone))

	for i := range set {
		p := &set[i]
		all = append(all, Pin{File: p.File, Name: p.Key, Source: p.Setter, Version: p.Tag()})
	}

	for i := range alone {
		p := &alone[i]
		all = append(all, Pin{File: p.File, Name: p.Symbol, Source: sourceOf(p), Version: p.Version})
	}

	return all, nil
}

// Of returns the Talos releases pins name, as compat.Releases does.
func Of(pins []Pin) []string {
	return compat.Releases(func(yield func(setter, version string) bool) {
		for _, p := range pins {
			if !yield(p.Source, p.Version) {
				return
			}
		}
	})
}

// sourceOf returns the setter that would write p, a pin of Talos, and nothing for any
// other. A marker of a package within the repository, after #, is a tool's that is
// built from it, as the next release's talosctl, and no cluster's.
func sourceOf(p *marker.Pin) string {
	if name, ok := p.Of(packageurl.TypeApk, "wolfi"); ok && name == "talosctl" {
		return compat.TalosctlPackage
	}

	if repository, ok := p.Repository(); ok && repository == compat.Image {
		return repository
	}

	of, err := packageurl.FromString(p.Purl)
	if name, ok := p.Of(packageurl.TypeGithub, "siderolabs"); err != nil || !ok ||
		name != "talos" || of.Subpath != "" {
		return ""
	}

	if file := of.Qualifiers.Map()["file_name"]; file != "" {
		return compat.Repo + "/releases/latest/download/" + file
	}

	return compat.Repo + ".git"
}
