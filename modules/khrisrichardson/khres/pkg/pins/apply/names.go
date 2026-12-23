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
// with its own.
type fileNames struct {
	// held are the values, by the purl of the file each names.
	held map[string][]pins.Pin
	// wrong is why the names of a purl's file can't move with its pins.
	wrong map[string]string
	// moved are the new names, by purl and the name before.
	moved map[string]map[string]string
}

// namesOf returns the names of release files that source holds, of which marked
// are the pins.
func namesOf(ctx context.Context, source tree.Tree, marked []marker.Pin) (*fileNames, error) {
	set, err := pins.Read(ctx, source)
	if err != nil {
		return nil, err
	}

	n := &fileNames{
		held: map[string][]pins.Pin{}, wrong: map[string]string{},
		moved: map[string]map[string]string{},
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
		n.wrong[purl] = wrongNames(purl, held, marked)
	}

	return n, nil
}

// wrongNames returns why the values held, names of the file of purl, can't
// move with its pins in marked: one names the file at a version no pin has, or a
// file holds two under one setter, which writes one value. It returns nothing
// when they can.
func wrongNames(purl string, held []pins.Pin, marked []marker.Pin) string {
	for i := range held {
		h := &held[i]

		if !slices.ContainsFunc(marked, func(p marker.Pin) bool {
			_, name, _ := p.ReleaseFile()

			return p.Purl == purl && name == h.Pinned()
		}) {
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

// move records that the pin was is now the pin at now.
func (n *fileNames) move(was, now *marker.Pin) {
	_, before, ok := was.ReleaseFile()
	if !ok {
		return
	}

	if n.moved[was.Purl] == nil {
		n.moved[was.Purl] = map[string]string{}
	}

	_, n.moved[was.Purl][before], _ = now.ReleaseFile()
}

// values returns the names that moved, by the file that holds each and its
// setter.
func (n *fileNames) values() map[string]map[string]string {
	out := map[string]map[string]string{}

	for purl, held := range n.held {
		for i := range held {
			name, ok := n.moved[purl][held[i].Pinned()]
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
