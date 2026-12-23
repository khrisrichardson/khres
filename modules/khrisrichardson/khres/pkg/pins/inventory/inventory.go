// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package inventory writes the pins of a workspace as a CycloneDX 1.6 bill of
// materials, from the values the marker package reads and the sources
// dagger.toml names.
//
// A component is one package at one version, named by its canonical Package
// URL (purl, ECMA-427) with what the value beside the marker says:
//
//   - an image's digest is its purl's version, and its tag the tag qualifier;
//   - a Git tag's commit is in the vcs_url qualifier, since it names a commit
//     and is not the hash of a file;
//   - a GitHub Action's version is its commit;
//   - a file's SHA-256 is the component's hash, and the * of a file_name is
//     replaced by the release's tag, so the purl has the file's real name.
//
// The places that pin it are its evidence's occurrences: the file, and the key
// or constant in it. They have no line numbers, and the bill has no serial
// number and no time, so the same pins give the same bytes.
package inventory

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	cdx "github.com/CycloneDX/cyclonedx-go"
	packageurl "github.com/package-url/packageurl-go"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
)

// configFile is where Dagger records the modules a workspace installs.
const configFile = "dagger.toml"

// The algorithms a pin fixes its content by, as the marker package names them.
const (
	sha1   = "sha1"
	sha256 = "sha256"
)

// The purl qualifiers the inventory reads or writes.
const (
	fileName = "file_name"
	tag      = "tag"
	vcsURL   = "vcs_url"
)

// leftOut says what the bill of materials does not hold.
const leftOut = "The packages this workspace pins by a marked value, and the modules " +
	configFile + " installs from elsewhere. It leaves out the packages that a go.mod or a " +
	"lockfile records."

// source matches a module from elsewhere at a full commit, the one form that
// fixes its content.
var source = regexp.MustCompile(
	`^github\.com/([^/@]+)/([^/@]+?)(?:\.git)?(?:/([^@]+))?@([0-9a-f]{40})$`)

// afterV finds the * of a file name that has the v of a version before it.
var afterV = regexp.MustCompile(`(^|[^A-Za-z0-9])v\*`)

// BOM returns the bill of materials of the workspace name, which pins marked
// and installs modules, the sources of dagger.toml's modules from elsewhere, by
// name. It fails for a module that is not at a full commit of a GitHub
// repository, and for a package pinned at one version by two digests.
func BOM(name string, marked []marker.Pin, modules map[string]string) (*cdx.BOM, error) {
	components := map[string]*cdx.Component{}

	var problems []error

	for i := range marked {
		pin := &marked[i]

		c, err := component(pin)
		if err == nil {
			err = add(components, c, pin.File, pin.Symbol)
		}

		if err != nil {
			problems = append(problems, fmt.Errorf("%s: line %d: %w", pin.File, pin.Line, err))
		}
	}

	for _, module := range slices.Sorted(maps.Keys(modules)) {
		symbol := "modules." + module + ".source"

		c, err := installed(modules[module])
		if err == nil {
			err = add(components, c, configFile, symbol)
		}

		if err != nil {
			problems = append(problems, fmt.Errorf("%s: %s: %w", configFile, symbol, err))
		}
	}

	if err := errors.Join(problems...); err != nil {
		return nil, err
	}

	return bill(name, components), nil
}

// Marshal returns bom as indented JSON, with each purl as written.
func Marshal(bom *cdx.BOM) (string, error) {
	var out bytes.Buffer

	enc := cdx.NewBOMEncoder(&out, cdx.BOMFileFormatJSON).SetPretty(true).SetEscapeHTML(false)
	if err := enc.Encode(bom); err != nil {
		return "", fmt.Errorf("encode the bill of materials: %w", err)
	}

	return out.String(), nil
}

// bill returns the bill of materials of the workspace name, with components in
// the order of their purls and each one's occurrences in that of their places.
func bill(name string, components map[string]*cdx.Component) *cdx.BOM {
	list := make([]cdx.Component, 0, len(components))

	for _, ref := range slices.Sorted(maps.Keys(components)) {
		c := components[ref]
		slices.SortFunc(*c.Evidence.Occurrences, func(a, b cdx.EvidenceOccurrence) int {
			return cmp.Or(cmp.Compare(a.Location, b.Location), cmp.Compare(a.Symbol, b.Symbol))
		})

		list = append(list, *c)
	}

	return &cdx.BOM{
		JSONSchema:  "http://cyclonedx.org/schema/bom-1.6.schema.json",
		BOMFormat:   cdx.BOMFormat,
		SpecVersion: cdx.SpecVersion1_6,
		Version:     1,
		Metadata: &cdx.Metadata{Component: &cdx.Component{
			BOMRef: name, Type: cdx.ComponentTypeApplication, Name: name, Description: leftOut,
		}},
		Components: &list,
		Compositions: &[]cdx.Composition{{
			Aggregate: cdx.CompositionAggregateIncomplete, Assemblies: &[]cdx.BOMReference{
				cdx.BOMReference(name),
			},
		}},
	}
}

// add adds c, pinned by symbol in file, to components, by purl. One already
// there gains the place, and the hash if it had none.
func add(components map[string]*cdx.Component, c *cdx.Component, file, symbol string) error {
	had, ok := components[c.PackageURL]
	if !ok {
		c.Evidence = &cdx.Evidence{Occurrences: &[]cdx.EvidenceOccurrence{}}
		components[c.PackageURL], had = c, c
	}

	switch {
	case had.Hashes == nil:
		had.Hashes = c.Hashes
	case c.Hashes != nil && !slices.Equal(*had.Hashes, *c.Hashes):
		return fmt.Errorf("%s has the digest %s, and %s in %s", c.PackageURL,
			(*c.Hashes)[0].Value, (*had.Hashes)[0].Value, (*had.Evidence.Occurrences)[0].Location)
	}

	*had.Evidence.Occurrences = append(*had.Evidence.Occurrences,
		cdx.EvidenceOccurrence{Location: file, Symbol: symbol})

	return nil
}

// component returns what pin pins, with no place.
func component(pin *marker.Pin) (*cdx.Component, error) {
	p, err := packageurl.FromString(pin.Purl)
	if err != nil {
		return nil, fmt.Errorf("%q: %w", pin.Purl, err)
	}

	qualifiers := p.Qualifiers.Map()
	kind, hashes := cdx.ComponentTypeApplication, (*[]cdx.Hash)(nil)
	p.Version = pin.Version

	switch {
	case p.Type == packageurl.TypeOCI:
		if pin.Algorithm == sha1 {
			return nil, fmt.Errorf("%s is an image, which no commit fixes", pin.Purl)
		}

		kind, p.Version, qualifiers[tag] = cdx.ComponentTypeContainer, "", pin.Version
		if pin.Digest != "" {
			p.Version = pin.Algorithm + ":" + pin.Digest
		}
	case pin.Algorithm == sha256:
		kind = cdx.ComponentTypeFile
		hashes = &[]cdx.Hash{{Algorithm: cdx.HashAlgoSHA256, Value: pin.Digest}}
	case pin.Algorithm == sha1 && pin.Digest != pin.Version:
		if p.Type != packageurl.TypeGithub {
			return nil, fmt.Errorf("%s has a commit, and no repository is known for its type", pin.Purl)
		}

		qualifiers[vcsURL] = "git+https://github.com/" + p.Namespace + "/" + p.Name + "@" + pin.Digest
	}

	if pattern, ok := qualifiers[fileName]; ok {
		kind, qualifiers[fileName] = cdx.ComponentTypeFile, named(pattern, pin.Version)
	}

	p.Qualifiers = packageurl.QualifiersFromMap(qualifiers)

	c := of(&p, kind, pin.Version)
	c.Hashes = hashes

	return c, nil
}

// named returns the name of the file that pattern matches in the release
// version: its * is the version, without the v the pattern already has.
func named(pattern, version string) string {
	if afterV.MatchString(pattern) {
		version = strings.TrimPrefix(version, "v")
	}

	return strings.ReplaceAll(pattern, "*", version)
}

// installed returns the module dagger.toml installs from from, with no place.
func installed(from string) (*cdx.Component, error) {
	m := source.FindStringSubmatch(from)
	if m == nil {
		return nil, fmt.Errorf("%q is not a GitHub repository at a full commit, which would fix "+
			"its content: want github.com/owner/repository@<commit>", from)
	}

	p := packageurl.NewPackageURL(packageurl.TypeGithub, m[1], m[2], m[4], nil, m[3])
	if err := p.Normalize(); err != nil {
		return nil, fmt.Errorf("%q: %w", from, err)
	}

	return of(p, cdx.ComponentTypeApplication, m[4]), nil
}

// of returns the component of the package p at version.
func of(p *packageurl.PackageURL, kind cdx.ComponentType, version string) *cdx.Component {
	purl := p.ToString()

	return &cdx.Component{
		BOMRef: purl, Type: kind, Group: p.Namespace, Name: p.Name, Version: version, PackageURL: purl,
	}
}
