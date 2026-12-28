// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package ownership

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"unicode"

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
		want: []string{"images and other both own the field image of a.yaml, at line 1"},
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
			ownedYAML: {{regionOne, whole}, {two, whole}},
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
		want: []string{"docs and two both own the region two of README.md, at line 5"},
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

// Two claims conflict when what they own meets in the file, whatever kinds of part and
// names they own it by, and not when it lies apart, only touches, or may be changed by one
// of them alone. Where they do not, Check lets no two change one thing.
func TestConflictsWhereClaimsMeet(t *testing.T) {
	const (
		nested  = "a:\n  b: 1\n  c: 2\n"
		marked  = "# BEGIN r\na: 1\n# END r\nb: 2\n"
		tabled  = "# BEGIN r\na = 1\n# END r\nb = 2\n"
		inner   = "<!-- BEGIN i -->\n1\n<!-- END i -->\n"
		nothing = "<!-- BEGIN i -->\n<!-- END i -->\n"
		outer   = "<!-- BEGIN o -->\n%s<!-- END o -->\n%s"
	)

	line := model.LineCommentRegions("#", "r")
	// owner owns the value it is given the name of, at the place it is given, if any.
	owner := &model.PartKind{
		Name: "Owner", Owns: "field",
		Mask: func(contents string, args []string) (model.Masked, error) {
			m := model.Masked{Text: contents, Values: []model.Value{{Name: args[0]}}}
			if len(args) == 1 {
				return m, nil
			}

			from, err := strconv.Atoi(args[1])
			if err != nil {
				return m, err
			}

			to, err := strconv.Atoi(args[2])
			m.Ranges = []model.Range{{Name: args[0], From: from, To: to}}

			return m, err
		},
	}

	for name, tc := range map[string]struct {
		contents string
		one, two model.Part
		want     string
	}{
		"a field in a field": {
			nested, model.Field("a"), model.Field("a", "b"),
			"one owns the field a of f, and two the field a.b, which is inside it, at line 2",
		},
		"a field around a field": {
			nested, model.Field("a", "c"), model.Field("a"),
			"two owns the field a of f, and one the field a.c, which is inside it, at line 3",
		},
		"a field in a field, in two documents": {
			nested + "---\n" + nested, model.Field("a"), model.Field("a", "b"),
			"one owns the field a of f, and two the field a.b, which is inside it, at line 2",
		},
		"a field in a field, below a comment": {
			"a:\n  b: 1\n# two\n  c: 2\n", model.Field("a"), model.Field("a", "c"),
			"one owns the field a of f, and two the field a.c, which is inside it, at line 4",
		},
		"fields side by side": {nested, model.Field("a", "b"), model.Field("a", "c"), ""},
		"a field in a region": {
			marked, line, model.Field("a"),
			"one owns the region r of f, and two the field a, which is inside it, at line 2",
		},
		"a field below a region": {marked, line, model.Field("b"), ""},
		"a TOML key in a region": {
			tabled, line, model.TOMLKeys("a"),
			"one owns the region r of f, and two the TOML key a, which is inside it, at line 2",
		},
		"a TOML key below a region": {tabled, line, model.TOMLKeys("b"), ""},
		"a TOML table and a key of it": {
			"[a]\nb = 1\n", model.TOMLKeys("a"), model.TOMLKeys("a.b"), "",
		},
		"an inline TOML table and a key of it": {
			"a = {b = 1}\n", model.TOMLKeys("a"), model.TOMLKeys("a.b"), "",
		},
		"a TOML table and a dotted key of it": {
			"a.b = 1\n", model.TOMLKeys("a"), model.TOMLKeys("a.b"), "",
		},
		"a TOML table around a region": {
			"[a]\n# BEGIN r\nb = 1\n# END r\n", model.TOMLKeys("a"), line, "",
		},
		"a TOML key in an array of tables": {
			"[[a]]\nb = 1\n", model.TOMLKeys("a.b"), model.TOMLKeys("a.*"),
			"one and two both own the TOML key a.b of f, at line 2",
		},
		"two TOML keys of a table": {
			"[a]\nb = 1\nc = 2\n", model.TOMLKeys("a.b"), model.TOMLKeys("a.c"), "",
		},
		"a region in a region": {
			fmt.Sprintf(outer, inner, ""), model.Regions("o"), model.Regions("i"),
			"one owns the region o of f, and two the region i, which is inside it, at line 3",
		},
		"an empty region in a region": {
			fmt.Sprintf(outer, nothing, ""), model.Regions("o"), model.Regions("i"),
			"one owns the region o of f, and two the region i, which is inside it, at line 3",
		},
		"the same empty region": {
			nothing, model.Regions("i"), model.Regions(),
			"one and two both own the region i of f, at line 2",
		},
		"the same empty TOML table": {
			"[a]\n", model.TOMLKeys("a"), model.TOMLKeys("*"),
			"one and two both own the TOML key a of f",
		},
		"an empty region below a region": {
			fmt.Sprintf(outer, "1\n", nothing), model.Regions("o"), model.Regions("i"), "",
		},
		"the same TOML table, and a key of each apart": {
			"b = 1\nc = 2\n[a]\n", model.TOMLKeys("a", "b"), model.TOMLKeys("a", "c"),
			"one and two both own the TOML key a of f",
		},
		"one name in two places": {
			nested, owner.Part("n", "0", "3"), owner.Part("n", "5", "9"), "",
		},
		"a kind with no ranges, by one name": {
			nested, model.Field("a"), owner.Part("a"), "one and two both own the field a of f",
		},
		"a kind with no ranges, by one name, first": {
			nested, owner.Part("a"), model.Field("a"), "one and two both own the field a of f",
		},
		"a kind with no ranges, by two names": {nested, model.Field("a"), owner.Part("b"), ""},
	} {
		claims := map[string][]claim{"f": {
			{regionOne, model.Output{Kind: model.Shared, Part: tc.one}},
			{"two", model.Output{Kind: model.Shared, Part: tc.two}},
		}}

		found, err := conflicts(claims, func(string) (string, error) { return tc.contents, nil })
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		var got string
		if len(found) > 0 {
			got = joined(found, nil).Error()
		}

		if got != tc.want {
			t.Errorf("%s: conflicts = %q, want %q", name, got, tc.want)
		}

		if at := changedByBoth(t, tc.contents, tc.one, tc.two); at != "" && got == "" {
			t.Errorf("%s: no conflict, but Check lets both write %q", name, at)
		}
	}
}

// changedByBoth returns contents with the first digit of it that Check lets both a
// generator that owns one of it and a generator that owns two of it change, changed, or
// nothing when there is none.
func changedByBoth(t *testing.T, contents string, one, two model.Part) string {
	t.Helper()

	gens := Declarations{
		regionOne: {Outputs: []model.Output{{Kind: model.Shared, Part: one, Paths: []string{"f"}}}},
		"two":     {Outputs: []model.Output{{Kind: model.Shared, Part: two, Paths: []string{"f"}}}},
	}
	at := func(contents string) fstest.MapFS {
		return fstest.MapFS{"f": {Data: []byte(contents)}}
	}

	for i, c := range contents {
		if !unicode.IsDigit(c) {
			continue
		}

		edited := contents[:i] + "8" + contents[i+1:]
		change := tree.Diff{From: at(contents), To: at(edited)}

		if gens.Check(t.Context(), regionOne, change) == nil &&
			gens.Check(t.Context(), "two", change) == nil {
			return edited
		}
	}

	return ""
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
