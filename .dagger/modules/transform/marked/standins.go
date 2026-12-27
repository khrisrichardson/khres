// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package marked

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
)

// standInSuffix ends the name of the stand-in of a file.
const standInSuffix = ".pins.yaml"

// StandIns are YAML files that hold the pins only a marker names, each with the setter
// it would have, so a pin transformer, which reads YAML setters alone, looks up a Go
// constant too. There is one for each file with such a pin, beside it.
//
// They go away with the setters: https://github.com/khrisrichardson/khres/issues/124.
type StandIns struct {
	// Files are the stand-ins' contents, by name.
	Files map[string]string

	// held are the pins of each stand-in, in its order, as indexes of the pins it was
	// made of.
	held map[string][]int
}

// StandInsOf returns the stand-ins of pins, those Read returns of source. It fails when
// source has a file where one would be.
func StandInsOf(ctx context.Context, source tree.Tree, pins []Pin) (*StandIns, error) {
	s := &StandIns{Files: map[string]string{}, held: map[string][]int{}}

	for i := range pins {
		p := &pins[i]
		if len(p.implied) == 0 {
			continue
		}

		name := p.File + standInSuffix
		s.held[name] = append(s.held[name], i)

		lines, err := khrespins.SetLines(keyAt(len(s.held[name])), &p.Pin)
		if err != nil {
			return nil, err
		}

		s.Files[name] += lines
	}

	for _, name := range slices.Sorted(maps.Keys(s.Files)) {
		if exists, err := source.Exists(ctx, name); err != nil {
			return nil, err
		} else if exists {
			return nil, fmt.Errorf("%s is where the lookup puts the pins of %s: rename it", name,
				strings.TrimSuffix(name, standInSuffix))
		}
	}

	return s, nil
}

// SourceOf returns the file that name stands in for, and name itself when it is none of
// s.
func (s *StandIns) SourceOf(name string) string {
	if _, ok := s.Files[name]; ok {
		return strings.TrimSuffix(name, standInSuffix)
	}

	return name
}

// Said returns text, what a transformer said of s, with each stand-in's name written as
// the file's it stands in for.
func (s *StandIns) Said(text string) string {
	for name := range s.Files {
		text = strings.ReplaceAll(text, name, s.SourceOf(name))
	}

	return text
}

// Move moves each of pins, those s was made of, to the version its stand-in has in
// after.
func (s *StandIns) Move(ctx context.Context, after tree.Tree, pins []Pin) error {
	for _, name := range slices.Sorted(maps.Keys(s.held)) {
		contents, err := after.Contents(ctx, name)
		if err != nil {
			return err
		}

		moved, err := marker.Read(name, contents)
		if err != nil {
			return err
		}

		was, err := marker.Read(name, s.Files[name])
		if err != nil {
			return err
		}

		held := s.held[name]
		if len(moved) != len(held) {
			return fmt.Errorf("the pin transformers left %d of the %d pins of %s", len(moved),
				len(held), s.SourceOf(name))
		}

		for k, i := range held {
			if moved[k].Symbol != was[k].Symbol || moved[k].Written != was[k].Written {
				return fmt.Errorf("the pin transformers left %s, of %s, where %s was",
					moved[k].Written, s.SourceOf(name), was[k].Written)
			}

			pins[i].Version, pins[i].Algorithm, pins[i].Digest =
				moved[k].Version, moved[k].Algorithm, moved[k].Digest
		}
	}

	return nil
}

// keyAt returns the key of a stand-in's pin at, from 1.
func keyAt(at int) string { return "pin" + strconv.Itoa(at) }
