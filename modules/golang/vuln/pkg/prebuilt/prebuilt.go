// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package prebuilt finds the packages whose prebuilt binaries a workspace
// pins, each Wolfi package and each file of a GitHub release, and registers
// them with the engine's discovery as a collection, each an item a check runs
// for on its own.
//
// It rests on the engine's discovery and tree packages, on the pins package,
// which reads the workspace's pins by their markers, and on the package that
// names a release's file. It reads a tree.Tree, with no Dagger
// in it.
package prebuilt

import (
	"context"
	"fmt"
	"slices"

	"github.com/khrisrichardson/khres/modules/cli/cli/pkg/releases/asset"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
)

// Packages are the packages whose prebuilt binaries the workspace pins, each
// keyed by its Package URL without a version, so a package keeps its key when
// its pin moves. An item reads the files that pin it.
const Packages = "prebuilt:packages"

//nolint:gochecknoinits // an owner registers its collection in init, as a database/sql driver does
func init() {
	discovery.Register(&discovery.Discovery{
		StandsIn: Packages,
		From:     pins.MarkedPatterns,
		Within:   pins.MarkedPatterns,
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
	Assets []asset.Asset
}

// Find returns the packages source pins, by their Package URLs, each file of a
// release by the name it has at the version pinned. A file no digest fixes is
// an error, since what it downloads may change.
func Find(ctx context.Context, source tree.Tree) (map[string]*Package, error) {
	all, err := pins.Marked(ctx, source)
	if err != nil {
		return nil, err
	}

	found := map[string]*Package{}

	for i := range all {
		pin := &all[i]

		one, err := packageOf(pin)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", pin.File, err)
		}

		if one != nil {
			add(found, one, pin.File)
		}
	}

	return found, nil
}

// packageOf returns what pin pins of a package with prebuilt binaries, and nil
// when it pins none, as a pin of a Git tag does.
func packageOf(pin *marker.Pin) (*Package, error) {
	if pin.MutableFile() {
		return nil, fmt.Errorf("line %d: %s is pinned at %s by no sha256, so the pin is not immutable",
			pin.Line, pin.Written, pin.Version)
	}

	purl, err := marker.Readable(pin.Purl)
	if err != nil {
		return nil, err
	}

	if name, ok := pin.Of("apk", "wolfi"); ok {
		return &Package{Purl: purl, Wolfi: []string{name + "=" + pin.Version}}, nil
	}

	repository, name, ok := pin.ReleaseFile()
	if !ok {
		return nil, nil //nolint:nilnil // no package, and nothing wrong
	}

	file, err := asset.Of(repository, name, pin.Version, pin.Algorithm+":"+pin.Digest)
	if err != nil {
		return nil, err
	}

	return &Package{Purl: purl, Assets: []asset.Asset{file}}, nil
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

	for _, file := range one.Assets {
		if !slices.Contains(of.Assets, file) {
			of.Assets = append(of.Assets, file)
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
		out[purl] = tree.EachExactly(p.Files)
	}

	return out, nil
}
