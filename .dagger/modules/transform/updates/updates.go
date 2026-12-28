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
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/requirements"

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
	Held            bool   `json:"held,omitempty"`
}

// Read returns the rules of source's update policy, as Of does. A source with none
// states nothing, so its pins take patches only.
func Read(
	ctx context.Context, source tree.Tree, cutoff func(days int) (string, error),
) (string, error) {
	p, err := Stated(ctx, source)
	if err != nil {
		return "", err
	}

	pins, err := marked.Read(ctx, source)
	if err != nil {
		return "", err
	}

	transformers, err := khrespins.ExplicitTransformers(ctx, source)
	if err != nil {
		return "", err
	}

	required, err := requirements.Pins(ctx, source)
	if err != nil {
		return "", err
	}

	return Of(p, pins, required, transformers, cutoff)
}

// Stated returns the policy source states, an empty one when it has no File.
func Stated(ctx context.Context, source tree.Tree) (*policy.Policy, error) {
	if ok, err := source.Exists(ctx, File); err != nil || !ok {
		return &policy.Policy{}, err
	}

	contents, err := source.Contents(ctx, File)
	if err != nil {
		return nil, err
	}

	p, err := policy.Read(contents)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", File, err)
	}

	return p, nil
}

// Of returns the rules p has for pins, a workspace's marked ones, as the pin
// transformers read them, and "" when there are no pins. A pin whose range p does not
// state may move to patches only. required are the requirements of its go.mod files,
// which p has rules for too, and have none here. transformers are the names of the
// workspace's explicit Transformers, which each state the policy of the pins that name
// them, and cutoff returns the release-age floor's cutoff for an age in days.
//
// It fails for a rule, or a name in one, that no pin it could move matches, and for two
// pins of one source that the policy tells apart.
func Of(
	p *policy.Policy, pins []marked.Pin, required []marker.Pin, transformers []string,
	cutoff func(days int) (string, error),
) (string, error) {
	followed := slices.DeleteFunc(slices.Clone(pins), func(pin marked.Pin) bool {
		return !follows(&pin, transformers)
	})
	if err := unmatched(p, pins, followed, required); err != nil {
		return "", err
	}

	rules := map[string]rule{}
	sources := map[khrespins.Source][]*marked.Pin{}

	var errs []error

	for i := range followed {
		pin := &followed[i]

		moves, err := ruleOf(p.For(&pin.Pin), cutoff)
		if err != nil {
			return "", err
		}

		// follows left out a setter that names no source.
		setter := setterOf(pin)
		source, _ := marked.LookedUpAt(setter)

		if sources[source] = append(sources[source], pin); len(sources[source]) > 1 {
			was := sources[source][0]
			if other := rules[setterOf(was)]; other != moves {
				errs = append(errs, fmt.Errorf(
					"${%s} is looked up once, but the update policy gives %s, in %s, %s, and %s, in %s, %s",
					setterOf(was), was.Written, was.File, said(other), pin.Written, pin.File, said(moves)))
			}
		}

		rules[setter] = moves
	}

	for _, of := range sources {
		for _, pin := range of {
			setter := setterOf(pin)
			if moves := rules[setter]; moves.AllowedVersions == "" {
				rules[setter] = patchesOnly(moves, of)
			}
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

// Cutoffs returns the release-age floor's cutoff of each of source's pins: cutoff of the
// days its update policy states for the pin, or of days when it states none or a
// Transformer of the pin's own states its policy.
func Cutoffs(
	ctx context.Context, source tree.Tree, days int, cutoff func(days int) (time.Time, error),
) (func(pin *marker.Pin) time.Time, error) {
	floor, err := cutoff(days)
	if err != nil {
		return nil, err
	}

	p, err := Stated(ctx, source)
	if err != nil {
		return nil, err
	}

	following, err := followersOf(ctx, source)
	if err != nil {
		return nil, err
	}

	own := map[place]time.Time{}

	for at, pin := range following {
		u := p.For(&pin)
		if u.ReleaseAgeDays == nil {
			continue
		}

		if own[at], err = cutoff(*u.ReleaseAgeDays); err != nil {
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

// followersOf returns the pins of source that follow its update policy.
func followersOf(ctx context.Context, source tree.Tree) (map[place]marker.Pin, error) {
	pins, err := marked.Read(ctx, source)
	if err != nil {
		return nil, err
	}

	transformers, err := khrespins.ExplicitTransformers(ctx, source)
	if err != nil {
		return nil, err
	}

	following := map[place]marker.Pin{}

	for i := range pins {
		if follows(&pins[i], transformers) {
			following[placeOf(&pins[i].Pin)] = pins[i].Pin
		}
	}

	return following, nil
}

// setterOf returns the setter pin is looked up by, or nothing when nothing can look it
// up, which the lookup's report says of it.
func setterOf(pin *marked.Pin) string {
	setter, err := pin.LookupSetter()
	if err != nil {
		return ""
	}

	return setter
}

// follows reports whether pin follows the update policy: a transformer looks it up at
// its source, and no explicit Transformer states what it moves to.
func follows(pin *marked.Pin, transformers []string) bool {
	setter := setterOf(pin)
	if _, ok := marked.LookedUpAt(setter); !ok {
		return false
	}

	return !khrespins.Explicit(setter, transformers)
}

// unmatched returns an error that names each rule of p that is about none of pins, or that
// says what they move to and is about none of followed, those that follow p. A rule may be
// about required alone, which are looked up apart.
func unmatched(p *policy.Policy, pins, followed []marked.Pin, required []marker.Pin) error {
	marks := func(of []marked.Pin) []marker.Pin {
		out := make([]marker.Pin, 0, len(of)+len(required))
		for i := range of {
			out = append(out, of[i].Pin)
		}

		return append(out, required...)
	}

	if err := p.Unmatched(marks(pins)); err != nil {
		return fmt.Errorf("%s: %w", File, err)
	}

	if err := p.UnmatchedMoves(marks(followed)); err != nil {
		return fmt.Errorf("%s: leaving out the pins that have a Transformer of their own or "+
			"are written from a file: %w", File, err)
	}

	return nil
}

// fullVersion matches a version with a major, a minor and a patch, which are all that a
// range of its patches needs, and a pre-release.
var fullVersion = regexp.MustCompile(`^v?(\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?)(?:\+[0-9A-Za-z.-]+)?$`)

// patchesOnly returns moves, which states no range, for pins, all of one source: they
// may move to the patches of the version they are at. They stay where they are when
// that is no one version with a major, a minor and a patch, or the source's versions
// are not SemVer, as an APK's are not.
func patchesOnly(moves rule, pins []*marked.Pin) rule {
	at := fullVersion.FindStringSubmatch(pins[0].Version)

	if at == nil || strings.HasPrefix(pins[0].Purl, "pkg:apk/") ||
		slices.ContainsFunc(pins, func(pin *marked.Pin) bool {
			return pin.Version != pins[0].Version
		}) {
		moves.Held = true

		return moves
	}

	moves.AllowedVersions = "~" + at[1]

	return moves
}

// ruleOf returns u as a pin transformer takes it.
func ruleOf(u policy.Update, cutoff func(days int) (string, error)) (rule, error) {
	if u.PreReleases && u.AllowedVersions == "" {
		return rule{}, fmt.Errorf(`%s: ignoreUnstable: false needs allowedVersions: "*"`, File)
	}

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
