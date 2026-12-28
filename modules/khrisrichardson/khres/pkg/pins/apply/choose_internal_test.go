// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package apply

import (
	"context"
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
)

// The versions a report offers of vitest at vitestAt: Renovate keeps its patches and its
// minor releases apart, as updates of one entry.
const (
	vitest, vitestAt            = "pkg:npm/vitest", "5.0.4"
	vitestPatch, vitestMinor    = "5.0.5", "5.1.2"
	vitestFile, whyOutside      = "v/env.yaml", "outside the policy"
	vitestDigest, vitestDigest2 = "sha512-cPODOMF8", "sha512-VIa2wXV2"
)

// Of several versions, a pin moves to the newest that the policy allows, and each newer
// one is held. It stays when none is allowed, when they have no order, or when the
// policy is not what says which it may move to.
func TestRunChooses(t *testing.T) {
	patch, minor := offer{vitestPatch, vitestDigest}, offer{vitestMinor, vitestDigest2}

	for name, tt := range map[string]struct {
		offers []offer
		// outside are the versions the policy keeps the pin from, and own is true when
		// something else says which it may move to.
		outside []string
		own     bool
		to      string
		held    []string
		refused string
		says    string
	}{
		"both allowed":            {offers: []offer{patch, minor}, to: vitestMinor},
		"the newest listed first": {offers: []offer{minor, patch}, to: vitestMinor},
		"patches alone": {
			offers: []offer{patch, minor}, outside: []string{vitestMinor}, to: vitestPatch,
			held: []string{vitestMinor},
		},
		"none allowed": {
			offers: []offer{patch, minor}, outside: []string{vitestMinor, vitestPatch},
			held: []string{vitestMinor, vitestPatch},
		},
		"one, not allowed": {
			offers: []offer{minor}, outside: []string{vitestMinor}, held: []string{vitestMinor},
		},
		"one said twice":      {offers: []offer{minor, minor}, to: vitestMinor},
		"one, by its own":     {offers: []offer{minor}, own: true, to: vitestMinor},
		"several, by its own": {offers: []offer{patch, minor}, own: true, says: "Transformer"},
		"no order": {
			offers: []offer{minor, {"canary", vitestDigest}}, refused: RuleOrder,
		},
	} {
		t.Run(name, func(t *testing.T) {
			pin := func(version string) string { return "V: " + version + " # pin: " + vitest + "\n" }
			ask := &Lookups{
				Versions: map[string]ReadVersion{
					"pkg:npm/": func(context.Context, string, string) (Standing, error) {
						return Standing{}, nil
					},
				},
				Outside: func([]marker.Pin) func(string) string {
					if tt.own {
						return nil
					}

					return func(version string) string {
						if slices.Contains(tt.outside, version) {
							return whyOutside
						}

						return ""
					}
				},
			}

			got, err := Run(t.Context(), tree.Files{vitestFile: pin(vitestAt)},
				reportOf(dep(t, vitest, vitestAt, "", tt.offers...)), ask)
			if err != nil {
				t.Fatal(err)
			}

			want := map[string]string{}
			if tt.to != "" {
				want[vitestFile] = pin(tt.to)
			}

			if !maps.Equal(got.Written, want) {
				t.Errorf("Written = %v; want %v", got.Written, want)
			}

			var held []Refusal
			for _, version := range tt.held {
				held = append(held, Refusal{
					File: vitestFile, Line: 1, Rule: RulePolicy,
					Message: "V: " + version + " waits: " + whyOutside,
				})
			}

			if !slices.Equal(got.Held, held) {
				t.Errorf("Held = %+v; want %+v", got.Held, held)
			}

			ended(t, got, tt.says == "" && tt.refused == "", tt.refused, tt.says)
		})
	}
}

// An image too new gives way to the newest older one that is not, and each it gave way
// for is held. The build date of no image older than the one taken is read, whichever
// order the report lists them in.
func TestRunChoosesOldEnough(t *testing.T) {
	const (
		imageFile                      = "x/env.yaml"
		oldest, taken, younger, newest = "v1.0.1", "v1.1.0", "v1.2.0", "v1.3.0"
	)

	// Each version's digest ends in its place among them.
	versions := []string{oldest, taken, younger, newest}
	digestOf := func(version string) string {
		return imageNew[:63] + strconv.Itoa(slices.Index(versions, version))
	}

	var read []string

	ask := lookups("")
	ask.Digest = func(_ context.Context, _, tag string) (string, bool, error) {
		return "sha256:" + digestOf(tag), true, nil
	}
	ask.TooNew = func(_ context.Context, _ []marker.Pin, image string) (string, error) {
		_, digest, _ := strings.Cut(image, "@sha256:")
		read = append(read, digest)

		if digest == digestOf(newest) || digest == digestOf(younger) {
			return "too new", nil
		}

		return "", nil
	}

	line := imageAt(imageRepository, first, imageOld)
	listed := slices.Clone(versions)
	dated := []string{digestOf(newest), digestOf(younger), digestOf(taken)}

	for range listed {
		read = nil
		offers := make([]offer, len(listed))

		for i, version := range listed {
			offers[i] = offer{version, "sha256:" + digestOf(version)}
		}

		got, err := Run(t.Context(), tree.Files{imageFile: line},
			reportOf(dep(t, image, first, "sha256:"+imageOld, offers...)), ask)
		if err != nil {
			t.Fatal(err)
		}

		if want := imageAt(imageRepository, taken, digestOf(taken)); got.Written[imageFile] != want {
			t.Errorf("of %v, Written = %v; want %s", listed, got.Written, want)
		}

		held := []Refusal{
			{File: imageFile, Line: 1, Rule: RuleTooNew, Message: "X: " + newest + " waits: too new"},
			{File: imageFile, Line: 1, Rule: RuleTooNew, Message: "X: " + younger + " waits: too new"},
		}
		if !slices.Equal(got.Held, held) {
			t.Errorf("of %v, Held = %+v; want %+v", listed, got.Held, held)
		}

		if !slices.Equal(read, dated) {
			t.Errorf("of %v, read the build dates of %v; want %v", listed, read, dated)
		}

		listed = append(listed[1:], listed[0])
	}
}

// The policy is asked of the version an Action's new commit is of, not of the commit.
func TestRunActionOutsidePolicy(t *testing.T) {
	from := &gitRepository{address: zotURL, tags: map[string]string{first: zotOld, newer: zotNew}}
	line := "z: project-zot/zot@" + zotOld + " # pin: " + zot + "\n"
	report := reportOf(dep(t, zot, zotOld, zotOld, offer{zotNew, zotNew}))

	for _, c := range []struct {
		why string
		own bool
	}{{"", false}, {whyOutside, false}, {"", true}} {
		ask := from.lookups()
		ask.Outside = func([]marker.Pin) func(string) string {
			if c.own {
				return nil
			}

			return func(version string) string {
				if version != newer {
					t.Errorf("the policy was asked of %s; want %s", version, newer)
				}

				return c.why
			}
		}

		got, err := Run(t.Context(), tree.Files{zotFile: line}, report, ask)
		if err != nil {
			t.Fatal(err)
		}

		if held := c.why == whyOutside; (len(got.Held) == 1) != held || (len(got.Written) == 0) != held ||
			len(got.Refused)+len(got.Unjudged) > 0 {
			t.Errorf("Run = %+v; want it held: %v", got, held)
		}
	}
}
