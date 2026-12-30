// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package updates says what a workspace's update policy lets its pins move to, and when: the
// age a release must have, the versions a rule leaves out, the pins that wait for approval
// and those that move together.
package updates

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
)

// File is the workspace's update policy, from its root.
const File = policy.File

// Cutoffs returns by when a release must have been published for each of source's pins to
// move to it at now: policy.Cutoff of the days a rule of its update policy states for the
// pin, or of the policy's ReleaseAgeDays when none does or a Transformer of the pin's own
// states what it moves to.
func Cutoffs(
	ctx context.Context, source tree.Tree, now time.Time,
) (func(pin *marker.Pin) time.Time, error) {
	p, err := policy.Stated(ctx, source)
	if err != nil {
		return nil, err
	}

	floor, err := policy.Cutoff(now, p.ReleaseAgeDays())
	if err != nil {
		return nil, err
	}

	p = p.On(now)

	following, err := followersOf(ctx, source)
	if err != nil {
		return nil, err
	}

	own := map[place]time.Time{}

	for at := range following {
		pin := following[at]

		u := p.For(&pin)
		if u.ReleaseAgeDays == nil {
			continue
		}

		if own[at], err = policy.Cutoff(now, *u.ReleaseAgeDays); err != nil {
			return nil, err
		}
	}

	return func(pin *marker.Pin) time.Time {
		if at, ok := own[placeOf(pin)]; ok {
			return at
		}

		return floor
	}, nil
}

// place is where a pin is.
type place struct {
	file string
	line int
}

// placeOf returns the place of pin.
func placeOf(pin *marker.Pin) place { return place{file: pin.File, line: pin.Line} }

// followersOf returns the pins of source that follow its update policy: all but those
// whose line names an explicit Transformer, which states what they move to.
func followersOf(ctx context.Context, source tree.Tree) (map[place]marker.Pin, error) {
	pins, err := khrespins.Marked(ctx, source)
	if err != nil {
		return nil, err
	}

	transformers, err := khrespins.ExplicitTransformers(ctx, source)
	if err != nil {
		return nil, err
	}

	following := map[place]marker.Pin{}
	lines := map[string][]string{}

	for i := range pins {
		file := pins[i].File
		if lines[file] == nil {
			contents, err := source.Contents(ctx, file)
			if err != nil {
				return nil, fmt.Errorf("read %s: %w", file, err)
			}

			lines[file] = strings.Split(contents, "\n")
		}

		set, _ := khrespins.Parse(lines[file][pins[i].Line-1])
		if !slices.ContainsFunc(set, func(p khrespins.Pin) bool {
			return khrespins.Explicit(p.Setter, transformers)
		}) {
			following[placeOf(&pins[i])] = pins[i]
		}
	}

	return following, nil
}
