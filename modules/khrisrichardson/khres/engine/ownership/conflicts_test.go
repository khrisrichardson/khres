// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package ownership

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// The files of fixtures.
const (
	ownedYAML   = "a.yaml"
	ownedReadme = "README.md"
	wholeFile   = "a.txt"
	otherFile   = "b.txt"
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

	images := model.Output{Kind: model.Shared, Part: model.Field("image")}
	engine := model.Output{Kind: model.Shared, Part: model.Field("engine")}

	whole := model.Output{Kind: model.Exclusive}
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
				{"one", model.Output{Kind: model.Shared, Part: model.Regions("one")}},
				{two, model.Output{Kind: model.Shared, Part: model.Regions(two)}},
			},
		},
	}, {
		name: "every region and one",
		byFile: map[string][]claim{
			ownedReadme: {
				{docsGen, model.Output{Kind: model.Shared, Part: model.Regions()}},
				{two, model.Output{Kind: model.Shared, Part: model.Regions(two)}},
			},
		},
		want: []string{"docs and two both own the region two of README.md"},
	}} {
		t.Run(tc.name, func(t *testing.T) {
			err := joined(conflicts(tc.byFile, readFixture))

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
	normalizer := &model.PartKind{Name: "Normalizer", Normalizes: true}

	for _, tc := range []struct {
		o    model.Output
		want bool
	}{
		{model.Output{Kind: model.Shared, Part: model.Layout()}, true},
		{model.Output{Kind: model.Shared, Part: normalizer.Part()}, true},
		{model.Output{Kind: model.Shared, Part: model.Cleanup()}, true},
		{model.Output{Kind: model.Shared, Part: model.Regions()}, false},
		{model.Output{Kind: model.Exclusive}, false},
	} {
		if got := yields(&tc.o); got != tc.want {
			t.Errorf("%v yields = %v, want %v", tc.o.Part, got, tc.want)
		}
	}
}

// joined returns err, why conflicts could not judge, or else found joined as
// one error, nil when there is none, as the tests read them.
func joined(found []ConflictError, err error) error {
	if err != nil {
		return err
	}

	errs := make([]error, 0, len(found))
	for _, c := range found {
		errs = append(errs, c)
	}

	return errors.Join(errs...)
}

// joinedClaims is joined of what Conflicts returns, without the files claimed.
func joinedClaims(_ []string, found []ConflictError, err error) error {
	return joined(found, err)
}

// Conflicts returns each file a generator claims, and each conflict at its
// file.
func TestConflictsClaimed(t *testing.T) {
	source := tree.Files{wholeFile: "a\n", otherFile: "b\n"}
	whole := model.Output{Kind: model.Exclusive, Paths: []string{wholeFile}}
	gens := Declarations{
		"first":  {Outputs: []model.Output{whole}},
		"second": {Outputs: []model.Output{whole, {Kind: model.Exclusive, Paths: []string{otherFile}}}},
	}

	claimed, found, err := gens.Conflicts(t.Context(), source)
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{wholeFile, otherFile}; !slices.Equal(claimed, want) {
		t.Errorf("claimed = %v, want %v", claimed, want)
	}

	if len(found) != 1 || found[0].File != wholeFile {
		t.Errorf("found = %+v, want one conflict at a.txt", found)
	}
}
