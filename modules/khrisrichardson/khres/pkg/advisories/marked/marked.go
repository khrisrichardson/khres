// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package marked finds the pins that a marker names as one ecosystem's packages, and
// raises each out of its known vulnerabilities, within the rules of a workspace.
//
// It is what the sources of advisories for such packages have in common. The ecosystem's
// package says how it names a package and how its database says what fixes one, and
// registers the source.
package marked

import (
	"context"
	"fmt"
	"slices"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/advisories"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
)

// Files are the files that may pin a package: every one with a marked pin.
var Files = []string{khrespins.MarkedFiles}

// Floors are what a source raises of Files: the values of the pins of YAML and Go files, as
// a floor, which the pins' owner chooses. It raises none of a TOML file, whose pins no part
// names.
var Floors = []declaration.Output{
	{
		Kind: declaration.Shared, Floor: true, Paths: declaration.YAMLFiles,
		Part: khrespins.SourceSetters(),
	},
	{
		Kind: declaration.Shared, Floor: true, Paths: []string{"**/*.go"},
		Part: khrespins.GoPins(),
	},
}

// Packages are the packages of one ecosystem: it returns the name the ecosystem gives the
// package pin is of, and false for a pin of any other.
type Packages func(pin *marker.Pin) (name string, ok bool)

// Fixer returns the version above version that fixes the most of what is known of the
// package name, of those that allowed takes, or version itself when there is none, and the
// IDs of what still affects it there.
type Fixer func(name, version string, allowed func(version string) bool) (
	to string, left []string, err error)

// Marks reports whether purl, as a marker has it, names one of p.
func (p Packages) Marks(purl string) bool {
	_, ok := p(&marker.Pin{Purl: purl})

	return ok
}

// Find returns the files of source that pin one of p, among those that Floors names.
func (p Packages) Find(ctx context.Context, source tree.Tree) ([]string, error) {
	pins, err := khrespins.Markers(ctx, source)
	if err != nil {
		return nil, err
	}

	var raised, files []string

	for i := range Floors {
		raised = append(raised, Floors[i].Paths...)
	}

	for i := range pins {
		if _, ok := p(&pins[i]); ok && !slices.Contains(files, pins[i].File) {
			files = append(files, pins[i].File)
		}
	}

	if len(files) == 0 {
		return nil, nil
	}

	return tree.Select(files, raised, nil)
}

// Pinned returns those of p that the files of source Find returns pin, by name, each with
// the versions they pin, sorted.
func (p Packages) Pinned(ctx context.Context, source tree.Tree) (map[string][]string, error) {
	files, err := p.Find(ctx, source)
	if err != nil {
		return nil, err
	}

	pinned := map[string][]string{}

	for _, file := range files {
		contents, err := source.Contents(ctx, file)
		if err != nil {
			return nil, err
		}

		pins, err := p.in(ctx, source, file, contents)
		if err != nil {
			return nil, err
		}

		for i := range pins {
			name, _ := p(&pins[i])
			if version := pins[i].Version; !slices.Contains(pinned[name], version) {
				pinned[name] = append(pinned[name], version)
				slices.Sort(pinned[name])
			}
		}
	}

	return pinned, nil
}

// Raise returns what file holds with each pin of one of p moved to the version fix returns
// of those that keeps lets it go to, and each pin that keeps holds below another or that
// fix leaves something of. With no keeps, a pin may go anywhere but one with a checksum, which
// stays: the checksum is of the version it has.
func (p Packages) Raise(
	ctx context.Context, file *advisories.File, keeps advisories.Keeps, fix Fixer,
) (string, []advisories.Held, error) {
	pins, err := p.in(ctx, file.Tree, file.Name, file.Contents)
	if err != nil {
		return "", nil, err
	}

	var (
		moved []marker.Pin
		held  []advisories.Held
	)

	for i := range pins {
		name, _ := p(&pins[i])

		to, kept, fixErr := within(&pins[i], name, keeps, fix)
		if fixErr != nil {
			return "", nil, fmt.Errorf("line %d: %s: %w", pins[i].Line, name, fixErr)
		}

		held = append(held, kept...)

		if to != pins[i].Version {
			pins[i].Version = to
			moved = append(moved, pins[i])
		}
	}

	if len(moved) == 0 {
		return file.Contents, held, nil
	}

	written, err := marker.Write(file.Name, file.Contents, moved)

	return written, held, err
}

// within returns the version that pin, of the package name, moves to: the one that fix
// returns when keeps lets it go there, or the one fix returns of those it may go to, with
// the other as held. What still affects the pin with every version allowed is held too, with
// no fix.
func within(
	pin *marker.Pin, name string, keeps advisories.Keeps, fix Fixer,
) (string, []advisories.Held, error) {
	to, unfixed, err := fix(name, pin.Version, func(string) bool { return true })
	if err != nil {
		return "", nil, err
	}

	at := advisories.Pin{
		File: pin.File, Line: pin.Line, Name: name, Purl: pin.Written, Version: pin.Version,
	}

	if pin.Digest != "" {
		keeps = withChecksum(keeps)
	}

	why := ""
	if keeps != nil && to != pin.Version {
		why = keeps(&at, to)
	}

	if why == "" {
		return to, leaves(&at, to, unfixed), nil
	}

	part, left, err := fix(name, pin.Version, func(v string) bool { return keeps(&at, v) == "" })
	if err != nil {
		return "", nil, err
	}

	fixed := slices.DeleteFunc(slices.Clone(left),
		func(id string) bool { return slices.Contains(unfixed, id) })
	held := leaves(&at, part, slices.DeleteFunc(left,
		func(id string) bool { return !slices.Contains(unfixed, id) }))

	if len(fixed) > 0 {
		held = append(held, advisories.Held{
			Pin: at, Fix: to, Vulnerabilities: fixed, Kept: at, Version: to, Why: why,
		})
	}

	return part, held, nil
}

// withChecksum returns keeps for a pin with a checksum, which it keeps from every version
// that keeps does not.
func withChecksum(keeps advisories.Keeps) advisories.Keeps {
	return func(pin *advisories.Pin, version string) string {
		if keeps != nil {
			if why := keeps(pin, version); why != "" {
				return why
			}
		}

		return "the pin has the checksum of " + pin.Version + ": write both"
	}
}

// leaves returns pin as held at version by ids, which no version fixes, or nothing without
// any.
func leaves(pin *advisories.Pin, version string, ids []string) []advisories.Held {
	if len(ids) == 0 {
		return nil
	}

	return []advisories.Held{{Pin: *pin, Vulnerabilities: ids, Kept: *pin, Version: version}}
}

// in returns the pins of p that contents, the file name of source, has, in the order of its
// lines. The mirrors are those of source's update policy, and none without a source. It
// fails as pins.Marked does, as on a setter with no marker beside it, whose pin nothing
// would raise.
func (p Packages) in(
	ctx context.Context, source tree.Tree, name, contents string,
) ([]marker.Pin, error) {
	alone := tree.Files{name: contents}

	if source != nil {
		ok, err := source.Exists(ctx, policy.File)
		if err == nil && ok {
			alone[policy.File], err = source.Contents(ctx, policy.File)
		}

		if err != nil {
			return nil, fmt.Errorf("the mirrors that %s names: %w", name, err)
		}
	}

	pins, err := khrespins.Marked(ctx, alone)
	if err != nil {
		return nil, err
	}

	return slices.DeleteFunc(pins, func(pin marker.Pin) bool {
		_, ok := p(&pin)

		return !ok
	}), nil
}
