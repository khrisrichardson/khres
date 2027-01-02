// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package floors raises the pins of any tree past their known vulnerabilities, within
// the tree's update policy, for the module's Floors generator and its HeldFixes check.
package floors

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/advisories"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"

	"dagger/pins/updates"
)

// File is the workspace's record of the known vulnerabilities of what it pins, from its
// root, as advisories.Write returns it.
const File = advisories.Recording

// Floored is what the floors make of a tree.
type Floored struct {
	// Edits are the edits of the files with a pin that moves.
	Edits tree.Edits
	// Files are those with a pin that was judged, in order, and Held the fixes that the
	// tree's update policy keeps out, and the pins of a version that a vulnerability names,
	// by file and line.
	Files []string
	Held  []Held
	// Unfixed says of each package with known vulnerabilities that no version fixes, or only
	// one that has others, which it has at the version that some of Files pin, each once,
	// sorted.
	Unfixed []string
	// Judged is whether a source of advisories found a pin. A file may have none, as a
	// go.mod that requires nothing.
	Judged bool
	// Unasked are the packages pinned that File was not asked about, so nothing says
	// whether one has a known vulnerability, each after its ecosystem.
	Unasked []string
	// Unread are the versions that File names one by one and nothing can order, as
	// advisories.Unread returns them, and the vulnerabilities that name none. A pin is of one
	// only when it is written the same.
	Unread []string
	// AskedOn is the day File was written, or "" when it does not say.
	AskedOn string
}

// Unjudged returns an error that names the packages that nothing was judged of, or nil.
func (f *Floored) Unjudged() error {
	if len(f.Unasked) == 0 {
		return nil
	}

	return fmt.Errorf("%s was not asked about: %s; write it again with the advisories generator",
		File, strings.Join(f.Unasked, ", "))
}

// Held is a fix that the update policy keeps out, or, when Named, a pin of a version that a
// vulnerability names, with no fix.
type Held struct {
	// File and Line are where the pin is, and Message says what it has, what would fix
	// it and what the policy says.
	File    string
	Line    int
	Message string
	Named   bool
}

// Of returns what the floors make of source: each pin that a registered source of
// advisories raises, and that a vulnerability of source's File affects, raised out of its
// reach, but where a rule of source's update policy keeps it. It fails without File. It
// reads nothing else, so the same tree always gives the same result. The caller imports the
// packages that register the sources.
func Of(ctx context.Context, source tree.Tree) (*Floored, error) {
	record, err := recorded(ctx, source)
	if err != nil {
		return nil, err
	}

	keeps, err := keepsOf(ctx, source)
	if err != nil {
		return nil, err
	}

	read, err := pinned(ctx, source)
	if err != nil {
		return nil, err
	}

	var out Floored
	if out.Unasked, err = advisories.Unasked(ctx, record, source); err != nil {
		return nil, err
	}

	if out.Unread, err = advisories.Unread(record); err != nil {
		return nil, err
	}

	if out.AskedOn, err = advisories.AskedOn(record); err != nil {
		return nil, err
	}

	if out.Judged, err = pinsAny(ctx, source); err != nil {
		return nil, err
	}

	unread, err := Unread(ctx, read)
	if err != nil {
		return nil, err
	}

	for _, file := range slices.Sorted(maps.Keys(read)) {
		if file == updates.File {
			continue
		}

		if !slices.Contains(unread.Files, file) {
			out.Files = append(out.Files, file)
		}

		raised, held, err := advisories.RaiseWithin(ctx, record,
			&advisories.File{Name: file, Contents: read[file], Tree: read}, keeps)
		if err != nil {
			return nil, err
		}

		if raised != read[file] {
			out.Edits = append(out.Edits, tree.Write(file, raised))
		}

		slices.SortStableFunc(held, func(a, b advisories.Held) int { return a.Pin.Line - b.Pin.Line })

		out.hold(held)
	}

	slices.Sort(out.Unfixed)
	out.Unfixed = slices.Compact(out.Unfixed)

	return &out, nil
}

// hold adds held, the pins of one file that stay with known vulnerabilities, to f.
func (f *Floored) hold(held []advisories.Held) {
	for i := range held {
		h := &held[i]
		at := Held{File: h.Pin.File, Line: h.Pin.Line}

		if h.Fix != "" {
			at.Message = message(h)
			f.Held = append(f.Held, at)

			continue
		}

		if len(h.Named) > 0 {
			at.Named = true
			at.Message = fmt.Sprintf("%s %s is a version that %s names, with no fix: pin another",
				h.Pin.Name, h.Version, strings.Join(h.Named, ", "))
			f.Held = append(f.Held, at)
		}

		left := slices.DeleteFunc(slices.Clone(h.Vulnerabilities),
			func(id string) bool { return slices.Contains(h.Named, id) })
		for _, t := range h.Trades {
			fixes := slices.DeleteFunc(slices.Clone(t.Fixes),
				func(id string) bool { return !slices.Contains(left, id) })
			if len(fixes) == 0 {
				continue
			}

			f.Unfixed = append(f.Unfixed, fmt.Sprintf("%s %s has %s, which %s fixes, but that has %s",
				h.Pin.Name, h.Version, strings.Join(fixes, ", "), t.Version, strings.Join(t.Has, ", ")))
			left = slices.DeleteFunc(left, func(id string) bool { return slices.Contains(fixes, id) })
		}

		if len(left) > 0 {
			f.Unfixed = append(f.Unfixed, fmt.Sprintf("%s %s has %s, which no version fixes",
				h.Pin.Name, h.Version, strings.Join(left, ", ")))
		}
	}
}

// pinsAny returns whether a registered source of advisories finds a pin in source.
func pinsAny(ctx context.Context, source tree.Tree) (bool, error) {
	sources := advisories.Sources()
	for i := range sources {
		s := &sources[i]

		pinned, err := s.Pinned(ctx, source)
		if err != nil {
			return false, fmt.Errorf("%s: the pinned packages: %w", s.Name, err)
		}

		if len(pinned) > 0 {
			return true, nil
		}
	}

	return false, nil
}

// recorded returns source's File.
func recorded(ctx context.Context, source tree.Tree) ([]byte, error) {
	ok, err := source.Exists(ctx, File)
	if err != nil {
		return nil, err
	}

	if !ok {
		return nil, fmt.Errorf("there is no %s, the known vulnerabilities of what the workspace "+
			"pins; write it with the advisories generator", File)
	}

	contents, err := source.Contents(ctx, File)

	return []byte(contents), err
}

// pinned returns the files of source that a registered source of advisories raises, and its
// update policy, which names the mirrors that a pin may name.
func pinned(ctx context.Context, source tree.Tree) (tree.Files, error) {
	read := tree.Files{}

	files, err := advisories.Pinning(ctx, source)
	if err != nil {
		return nil, err
	}

	ok, err := source.Exists(ctx, updates.File)
	if err != nil {
		return nil, err
	}

	if ok {
		files = append(files, updates.File)
	}

	for _, file := range files {
		if read[file], err = source.Contents(ctx, file); err != nil {
			return nil, err
		}
	}

	return read, nil
}

// keepsOf returns what says why source's update policy keeps a pin from a version, or why it
// keeps a release from a pre-release when source has none.
func keepsOf(ctx context.Context, source tree.Tree) (advisories.Keeps, error) {
	kept, err := updates.Kept(ctx, source)
	if err != nil {
		return nil, err
	}

	return func(pin *advisories.Pin, version string) string {
		purl, err := marker.Canonical(pin.Purl)
		if err != nil {
			return fmt.Sprintf("no rule can be read for it: %v", err)
		}

		return kept(&marker.Pin{
			File: pin.File, Line: pin.Line, Symbol: pin.Name,
			Written: pin.Purl, Purl: purl, Version: pin.Version,
		}, version)
	}, nil
}

// message says what the pin of h has, what fixes it, and what keeps it from there.
func message(h *advisories.Held) string {
	fix := fmt.Sprintf("%s %s has %s, which %s fixes", h.Pin.Name, h.Pin.Version,
		strings.Join(h.Vulnerabilities, ", "), h.Fix)
	if h.Kept == h.Pin {
		return fix + ", but " + h.Why
	}

	if h.Kept.Version == "" {
		return fmt.Sprintf("%s. That brings in %s %s in %s, but %s",
			fix, h.Kept.Name, h.Version, h.Kept.File, h.Why)
	}

	return fmt.Sprintf("%s. That moves %s from %s to %s in %s, but %s",
		fix, h.Kept.Name, h.Kept.Version, h.Version, h.Kept.File, h.Why)
}
