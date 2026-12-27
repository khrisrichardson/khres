// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package updates turns a workspace's update policy into what the pin transformers
// take: a rule for each setter.
//
// The transformers look a pin up by its setter, so two pins that share one can only
// have one rule. It goes away with the setters:
// https://github.com/khrisrichardson/khres/issues/124.
package updates

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"

	"dagger/transform/marked"
)

// File is the workspace's update policy, from its root.
const File = "update-policy.yaml"

// rule is what a pin transformer lets the pins of one source move to: kustomize's
// UpdateRule, which refuses a field that it doesn't know.
type rule struct {
	AllowedVersions string `json:"allowedVersions,omitempty"`
	PreReleases     bool   `json:"preReleases,omitempty"`
	ReleasedBefore  string `json:"releasedBefore,omitempty"`
}

// Read returns the rules of source's update policy, as Of does, and "" when source has
// none.
func Read(
	ctx context.Context, source tree.Tree, cutoff func(days int) (string, error),
) (string, error) {
	if ok, err := source.Exists(ctx, File); err != nil || !ok {
		return "", err
	}

	contents, err := source.Contents(ctx, File)
	if err != nil {
		return "", err
	}

	p, err := policy.Read(contents)
	if err != nil {
		return "", fmt.Errorf("%s: %w", File, err)
	}

	pins, err := marked.Read(ctx, source)
	if err != nil {
		return "", err
	}

	transformers, err := khrespins.ExplicitTransformers(ctx, source)
	if err != nil {
		return "", err
	}

	return Of(p, pins, transformers, cutoff)
}

// Of returns the rules p has for pins, a workspace's marked ones, as the pin
// transformers read them, and "" when it has none. transformers are the names of the
// workspace's explicit Transformers, which each state the policy of the pins that name
// them, and cutoff returns the release-age floor's cutoff for an age in days.
//
// It fails for a rule, or a name in one, that no pin it could move matches, and for two
// pins of one source that the policy tells apart.
func Of(
	p *policy.Policy, pins []marked.Pin, transformers []string,
	cutoff func(days int) (string, error),
) (string, error) {
	followed := slices.DeleteFunc(slices.Clone(pins), func(pin marked.Pin) bool {
		return !follows(&pin, transformers)
	})
	if err := unmatched(p, pins, followed); err != nil {
		return "", err
	}

	rules := map[string]rule{}
	first := map[khrespins.Source]*marked.Pin{}

	var errs []error

	for i := range followed {
		pin := &followed[i]

		moves, err := ruleOf(p.For(&pin.Pin), cutoff)
		if err != nil {
			return "", err
		}

		// follows left out a setter that names no source.
		source, _ := marked.LookedUpAt(pin.Setter())
		if was := first[source]; was == nil {
			first[source] = pin
		} else if other, _ := ruleOf(p.For(&was.Pin), cutoff); other != moves {
			errs = append(errs, fmt.Errorf(
				"${%s} is looked up once, but the update policy gives %s, in %s, %s, and %s, in %s, %s",
				was.Setter(), was.Written, was.File, said(other), pin.Written, pin.File, said(moves)))
		}

		if moves != (rule{}) {
			rules[pin.Setter()] = moves
		}
	}

	if err := errors.Join(errs...); err != nil || len(rules) == 0 {
		return "", err
	}

	contents, err := json.Marshal(rules)
	if err != nil {
		return "", fmt.Errorf("write the update rules: %w", err)
	}

	return string(contents), nil
}

// follows reports whether pin follows the update policy: a transformer looks it up at
// its source, and no explicit Transformer states what it moves to.
func follows(pin *marked.Pin, transformers []string) bool {
	setter := pin.Setter()
	if _, ok := marked.LookedUpAt(setter); !ok {
		return false
	}

	return !khrespins.Explicit(setter, transformers)
}

// unmatched returns an error that names each rule of p that moves none of pins, and
// whether that is since none of followed, those that follow p, matches it.
func unmatched(p *policy.Policy, pins, followed []marked.Pin) error {
	marks := func(of []marked.Pin) []marker.Pin {
		out := make([]marker.Pin, len(of))
		for i := range of {
			out[i] = of[i].Pin
		}

		return out
	}

	if err := p.Unmatched(marks(pins)); err != nil {
		return fmt.Errorf("%s: %w", File, err)
	}

	if err := p.Unmatched(marks(followed)); err != nil {
		return fmt.Errorf("%s: leaving out the pins that have a Transformer of their own or "+
			"are written from a file: %w", File, err)
	}

	return nil
}

// ruleOf returns u as a pin transformer takes it.
func ruleOf(u policy.Update, cutoff func(days int) (string, error)) (rule, error) {
	moves := rule{AllowedVersions: u.AllowedVersions, PreReleases: u.PreReleases}
	if u.ReleaseAgeDays == nil {
		return moves, nil
	}

	at, err := cutoff(*u.ReleaseAgeDays)
	moves.ReleasedBefore = at

	return moves, err
}

// said returns moves in words, for an error.
func said(moves rule) string {
	if moves == (rule{}) {
		return "no rule"
	}

	contents, err := json.Marshal(moves)
	if err != nil {
		return err.Error()
	}

	return string(contents)
}
