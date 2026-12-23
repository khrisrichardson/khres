// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package prebuilt finds the packages whose prebuilt binaries a workspace
// pins, each Wolfi package and each file of a GitHub release, and registers
// them with the engine's discovery as a collection, each an item a check runs
// for on its own.
//
// It rests on the engine's discovery and tree packages, on the pins package,
// which reads the workspace's pins, and on the packages that read a Wolfi
// package's setter and a release file's. It reads a tree.Tree, with no Dagger
// in it.
package prebuilt

import (
	"context"
	"fmt"
	"slices"

	release "github.com/khrisrichardson/khres/modules/cli/cli/api/v1alpha1"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/wolfi-dev/os/pkg/wolfios"
)

// Packages are the packages whose prebuilt binaries the workspace pins, each
// keyed by its Package URL without a version, so a package keeps its key when
// its pin moves. An item reads the files that pin it.
const Packages = "prebuilt:packages"

//nolint:gochecknoinits // an owner registers its collection in init, as a database/sql driver does
func init() {
	discovery.Register(&discovery.Discovery{
		StandsIn: Packages,
		From:     pins.Patterns,
		Within:   pins.Patterns,
		Items:    items,
	})
}

// Package is a package whose prebuilt binaries the workspace pins, at each
// version it pins it at.
type Package struct {
	// Purl is the package's Package URL, without a version.
	Purl string
	// Files are the files that pin it, sorted.
	Files []string
	// Wolfi are the versions of a Wolfi package, as apk names them:
	// name=version.
	Wolfi []string
	// Assets are the files of a GitHub release.
	Assets []release.Asset
}

// Find returns the packages source pins, by their Package URLs. A file a
// setter names by a pattern takes its name from the ?asset setter beside it, in
// the same file, so each file may pin a release of its own.
func Find(ctx context.Context, source tree.Tree) (map[string]*Package, error) {
	all, err := pins.Read(ctx, source)
	if err != nil {
		return nil, err
	}

	names := map[string]map[string]string{}

	for i := range all {
		if _, ok := pins.NamesFile(all[i].Setter); ok {
			if names[all[i].File] == nil {
				names[all[i].File] = map[string]string{}
			}

			names[all[i].File][all[i].Setter] = all[i].Pinned()
		}
	}

	found := map[string]*Package{}

	for i := range all {
		pin := &all[i]

		one, err := packageOf(pin, names[pin.File])
		if err != nil {
			return nil, fmt.Errorf("%s: %w", pin.File, err)
		}

		if one == nil {
			continue
		}

		if one.Purl, err = pins.Purl(pin.Setter); err != nil {
			return nil, fmt.Errorf("%s: %w", pin.File, err)
		}

		add(found, one, pin.File)
	}

	return found, nil
}

// packageOf returns what pin pins of a package with prebuilt binaries, and nil
// when it pins none, as a pin of a Git tag does. names holds the file name each
// ?asset setter of the same file pins.
func packageOf(pin *pins.Pin, names map[string]string) (*Package, error) {
	if wolfios.IsSetter(pin.Setter) {
		name, err := wolfios.Package(pin.Setter)
		if err != nil {
			return nil, err
		}

		return &Package{Wolfi: []string{name + "=" + pin.Pinned()}}, nil
	}

	pinned := map[string]string{pin.Setter: pin.Pinned()}

	for setter, name := range names {
		if of, _ := pins.NamesFile(setter); of == pin.Setter {
			pinned[setter] = name
		}
	}

	assets, err := release.PinnedAssets(pinned)
	if err != nil || len(assets) == 0 {
		return nil, err
	}

	return &Package{Assets: assets}, nil
}

// add adds what file pins of one to the package of its Purl in found, once.
func add(found map[string]*Package, one *Package, file string) {
	of, ok := found[one.Purl]
	if !ok {
		of = &Package{Purl: one.Purl}
		found[one.Purl] = of
	}

	of.Files = insert(of.Files, file)

	for _, version := range one.Wolfi {
		of.Wolfi = insert(of.Wolfi, version)
	}

	for _, asset := range one.Assets {
		if !slices.Contains(of.Assets, asset) {
			of.Assets = append(of.Assets, asset)
		}
	}
}

// insert returns sorted with value in its place, once.
func insert(sorted []string, value string) []string {
	at, ok := slices.BinarySearch(sorted, value)
	if ok {
		return sorted
	}

	return slices.Insert(sorted, at, value)
}

// items returns the files that pin each package of source, by its Package URL.
func items(ctx context.Context, source tree.Tree) (map[string][]string, error) {
	found, err := Find(ctx, source)
	if err != nil {
		return nil, err
	}

	out := map[string][]string{}
	for purl, p := range found {
		out[purl] = p.Files
	}

	return out, nil
}
