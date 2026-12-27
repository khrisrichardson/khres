// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package apply

import (
	"context"
	"fmt"
	"slices"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
)

// fileNames are the values of a tree that hold only the name of a release's
// file. Such a value has no marker, since it is no pin, and left behind when its
// pin moves it would name a file the new release does not have. Its pin is the one
// whose file has that name, so of one file pinned at two versions each name moves
// with its own. Where a report tells the pins of one version apart by the file that
// holds them, a name's pin is the one in its own file.
type fileNames struct {
	// held are the values, by the purl of the file each names.
	held map[string][]pins.Pin
	// wrong is why the names of a purl's file can't move with its pins.
	wrong map[string]string
	// moved are the new names of the values that name a file.
	moved map[movedName]string
}

// movedName is the name before of purl's file, in the values of file, or in those of
// every file when it is empty.
type movedName struct {
	purl, before, file string
}

// namesOf returns the names of release files that source holds, of which marked
// are the pins, and entries what the report says of them.
func namesOf(
	ctx context.Context, source tree.Tree, marked []marker.Pin, entries []entry,
) (*fileNames, error) {
	set, err := pins.Read(ctx, source)
	if err != nil {
		return nil, err
	}

	n := &fileNames{
		held: map[string][]pins.Pin{}, wrong: map[string]string{},
		moved: map[movedName]string{},
	}

	apart := map[key]bool{}

	for i := range entries {
		if entries[i].file != "" {
			apart[entries[i].key] = true
		}
	}

	for i := range set {
		of, ok := pins.NamesFile(set[i].Setter)
		if !ok {
			continue
		}

		var purl string
		if purl, err = pins.Purl(of); err != nil {
			return nil, err
		}

		if purl, err = marker.Canonical(purl); err != nil {
			return nil, err
		}

		n.held[purl] = append(n.held[purl], set[i])
	}

	for purl, held := range n.held {
		n.wrong[purl] = wrongNames(purl, held, marked, apart)
	}

	return n, nil
}

// wrongNames returns why the values held, names of the file of purl, can't
// move with its pins in marked: one names the file at a version no pin has, a file
// holds two under one setter, which writes one value, or one is in a file with no pin
// of it when apart has the pins, which then move file by file. It returns nothing
// when they can.
func wrongNames(purl string, held []pins.Pin, marked []marker.Pin, apart map[key]bool) string {
	for i := range held {
		h := &held[i]

		var named, beside, split bool

		for k := range marked {
			p := &marked[k]
			if _, name, _ := p.ReleaseFile(); p.Purl != purl || name != h.Pinned() {
				continue
			}

			named, beside = true, beside || p.File == h.File
			split = split || apart[keyOf(p)]
		}

		if split && !beside {
			return fmt.Sprintf("%s of %s names %s, which other files pin and the report tells apart: "+
				"write the name in the file of the pin it goes with", h.Key, h.File, h.Pinned())
		}

		if !named {
			return fmt.Sprintf("%s of %s names %s, which is the file of no pin: write the name of "+
				"the pinned file there", h.Key, h.File, h.Pinned())
		}

		if slices.ContainsFunc(held[:i], func(o pins.Pin) bool {
			return o.File == h.File && o.Setter == h.Setter && o.Pinned() != h.Pinned()
		}) {
			return fmt.Sprintf("%s names the file at two versions by one setter, ${%s}, which writes "+
				"one name: keep one of them", h.File, h.Setter)
		}
	}

	return ""
}

// move records that the pin was is now the pin at now, for the names in file, or in
// every file when it is empty.
func (n *fileNames) move(was, now *marker.Pin, file string) {
	_, before, ok := was.ReleaseFile()
	if !ok {
		return
	}

	_, n.moved[movedName{was.Purl, before, file}], _ = now.ReleaseFile()
}

// values returns the names that moved, by the file that holds each and its
// setter.
func (n *fileNames) values() map[string]map[string]string {
	out := map[string]map[string]string{}

	for purl, held := range n.held {
		for i := range held {
			name, ok := n.moved[movedName{purl, held[i].Pinned(), ""}]
			if !ok {
				name, ok = n.moved[movedName{purl, held[i].Pinned(), held[i].File}]
			}

			if !ok {
				continue
			}

			if out[held[i].File] == nil {
				out[held[i].File] = map[string]string{}
			}

			out[held[i].File][held[i].Setter] = name
		}
	}

	return out
}
