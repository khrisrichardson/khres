// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package ownership

import (
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"
)

// The files of fixtures.
const (
	ownedYAML   = "a.yaml"
	ownedReadme = "README.md"
)

// The names of the tests' images and docs generators.
const (
	imagesGen = "images"
	docsGen   = "docs"
)

// fixtures is a YAML file with two fields, and a README with two regions.
var fixtures = map[string]string{
	ownedYAML:   "image: ghcr.io/a:v1\nengine: v2\n",
	ownedReadme: "<!-- BEGIN one -->\n1\n<!-- END one -->\n<!-- BEGIN two -->\n2\n<!-- END two -->\n",
}

func readFixture(file string) (string, error) { return fixtures[file], nil }

// Claims conflict when one writes a file whole and another claims any of it,
// or two own the same of it, and not otherwise.
func TestConflicts(t *testing.T) {
	const engineGen, two = "engine", "two"

	images := declaration.Output{Kind: declaration.Shared, Part: declaration.Field("image")}
	engine := declaration.Output{Kind: declaration.Shared, Part: declaration.Field("engine")}

	whole := declaration.Output{Kind: declaration.Exclusive}
	for _, tc := range []struct {
		name   string
		byFile map[string][]claim
		want   []string
	}{{
		name: "disjoint fields",
		byFile: map[string][]claim{
			ownedYAML: {{imagesGen, images}, {engineGen, engine}},
		},
	}, {
		name: "one generator's claims",
		byFile: map[string][]claim{
			ownedYAML: {{imagesGen, images}, {imagesGen, whole}},
		},
	}, {
		name: "the same field",
		byFile: map[string][]claim{
			ownedYAML: {{imagesGen, images}, {otherGen, images}},
		},
		want: []string{"images and other both own the field image of a.yaml"},
	}, {
		name: "whole and part",
		byFile: map[string][]claim{
			ownedYAML: {{engineGen, engine}, {"render", whole}},
		},
		want: []string{"render writes a.yaml whole, and engine claims Field(engine) of it"},
	}, {
		name: "a part the file does not hold",
		byFile: map[string][]claim{
			ownedReadme: {{engineGen, engine}, {"render", whole}},
		},
	}, {
		name: "whole twice",
		byFile: map[string][]claim{
			ownedYAML: {{"one", whole}, {two, whole}},
		},
		want: []string{"one and two both write a.yaml whole"},
	}, {
		name: "named regions apart",
		byFile: map[string][]claim{
			ownedReadme: {
				{"one", declaration.Output{Kind: declaration.Shared, Part: declaration.Regions("one")}},
				{two, declaration.Output{Kind: declaration.Shared, Part: declaration.Regions(two)}},
			},
		},
	}, {
		name: "every region and one",
		byFile: map[string][]claim{
			ownedReadme: {
				{docsGen, declaration.Output{Kind: declaration.Shared, Part: declaration.Regions()}},
				{two, declaration.Output{Kind: declaration.Shared, Part: declaration.Regions(two)}},
			},
		},
		want: []string{"docs and two both own the region two of README.md"},
	}} {
		t.Run(tc.name, func(t *testing.T) {
			err := conflicts(tc.byFile, readFixture)

			var got []string
			if err != nil {
				got = strings.Split(err.Error(), "\n")
			}

			if strings.Join(got, "\n") != strings.Join(tc.want, "\n") {
				t.Errorf("conflicts = %q, want %q", got, tc.want)
			}
		})
	}
}

// A normalizer's claim and a Cleanup yield; every other claim does not.
func TestYields(t *testing.T) {
	normalizer := &declaration.PartKind{Name: "Normalizer", Normalizes: true}

	for _, tc := range []struct {
		o    declaration.Output
		want bool
	}{
		{declaration.Output{Kind: declaration.Shared, Part: declaration.Layout()}, true},
		{declaration.Output{Kind: declaration.Shared, Part: normalizer.Part()}, true},
		{declaration.Output{Kind: declaration.Shared, Part: declaration.Cleanup()}, true},
		{declaration.Output{Kind: declaration.Shared, Part: declaration.Regions()}, false},
		{declaration.Output{Kind: declaration.Exclusive}, false},
	} {
		if got := yields(&tc.o); got != tc.want {
			t.Errorf("%v yields = %v, want %v", tc.o.Part, got, tc.want)
		}
	}
}
