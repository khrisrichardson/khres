// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package ownership

import (
	"cmp"
	"context"
	"strconv"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/tree"
)

// versionsFile is a file of versions, one name: version line each.
const versionsFile = "versions.txt"

// aRaised is a versions file of a: 1 and b: 2 with a raised to 3.
const aRaised = "a: 3\nb: 2\n"

// The names of the tests' generators: the versions owner, a floor of the
// versions, and another, which claims what one of them does.
const (
	ownerGen = "owner"
	floorGen = "floor"
	otherGen = "other"
)

// versionKind is a kind of part that owns every version of a versions file and
// orders them as integers, as a kind with an Order does.
var versionKind = &declaration.PartKind{
	Name: "Versions",
	Mask: func(contents string, _ []string) (declaration.Masked, error) {
		var m declaration.Masked

		var b strings.Builder

		for line := range strings.Lines(contents) {
			name, version, ok := strings.Cut(strings.TrimSuffix(line, "\n"), ": ")
			if !ok {
				b.WriteString(line)

				continue
			}

			m.Values = append(m.Values, declaration.Value{Name: name, Content: version})
			b.WriteString(name + ": " + declaration.Owned + "\n")
		}

		m.Text = b.String()

		return m, nil
	},
	Owns: "version",
	Order: func(_, a, b string) (int, error) {
		x, err := strconv.Atoi(a)
		if err != nil {
			return 0, err
		}

		y, err := strconv.Atoi(b)
		if err != nil {
			return 0, err
		}

		return cmp.Compare(x, y), nil
	},
}

// blockKind is versionKind as a kind that masks the whole file as one block,
// so a value added or dropped leaves the text the same, as a region's does.
var blockKind = &declaration.PartKind{
	Name: "VersionBlock",
	Mask: func(contents string, args []string) (declaration.Masked, error) {
		m, err := versionKind.Mask(contents, args)
		m.Text = declaration.Owned

		return m, err
	},
	Owns:  versionKind.Owns,
	Order: versionKind.Order,
}

// The outputs of the owner of the versions, of a floor on them, and of a
// normalizer that lays the file out.
var (
	versionsOwner = declaration.Output{
		Kind: declaration.Shared, Paths: []string{versionsFile}, Part: versionKind.Part(),
	}
	versionsFloor = declaration.Output{
		Kind: declaration.Shared, Paths: []string{versionsFile}, Part: versionKind.Part(), Floor: true,
	}
	versionsLayout = declaration.Output{
		Kind: declaration.Shared, Paths: []string{versionsFile}, Part: declaration.Layout(),
	}
)

// A floor may raise a value another output owns, and do nothing else: not
// lower one, raise one no other output owns, add or drop one, change what no
// output of its claims, or raise one to what its kind cannot order.
func TestFloorCheck(t *testing.T) {
	const (
		before  = "# Versions.\na: 1\nb: 2\n"
		lowered = "# Versions.\na: 0\nb: 2\n"
	)

	owned := map[string][]declaration.Output{ownerGen: {versionsOwner}}
	floor := []declaration.Output{versionsFloor}
	floorAndLayout := []declaration.Output{versionsFloor, versionsLayout}

	checkChanges(t, versionsFile, before, []change{
		{"a floor raises an owned value", "# Versions.\na: 3\nb: 2\n", floor, owned, true},
		{"a floor leaves every value", before, floor, owned, true},
		{"a floor lowers a value", "# Versions.\na: 1\nb: 1\n", floor, owned, false},
		{"a floor raises a value no other owns", "# Versions.\na: 3\nb: 2\n", floor, nil, false},
		{"a floor adds a value", before + "c: 1\n", floor, owned, false},
		{"a floor drops a value", "# Versions.\na: 1\n", floor, owned, false},
		{"a floor changes what it does not claim", "# Edited.\na: 3\nb: 2\n", floor, owned, false},
		{
			"a floor raises to what its kind cannot order",
			"# Versions.\na: x\nb: 2\n", floor, owned, false,
		},
		{
			"a floor beside a normalizer raises a value",
			"# Edited.\na: 3\nb: 2\n", floorAndLayout, owned, true,
		},
		{
			"a floor beside a normalizer lowers a value",
			lowered, floorAndLayout, owned, false,
		},
		{
			"a normalizer beside another's floor changes the values",
			lowered,
			[]declaration.Output{versionsLayout},
			map[string][]declaration.Output{floorGen: floor},
			true,
		},
		{
			"a normalizer beside an owner changes a value",
			lowered,
			[]declaration.Output{versionsLayout},
			owned, false,
		},
	})
}

// A floor of a part masked as one block may not add or drop a value, though
// the text around the part stays the same.
func TestFloorCheckBlock(t *testing.T) {
	part := blockKind.Part()
	owned := map[string][]declaration.Output{ownerGen: {{
		Kind: declaration.Shared, Paths: []string{versionsFile}, Part: part,
	}}}
	floor := []declaration.Output{{
		Kind: declaration.Shared, Paths: []string{versionsFile}, Part: part, Floor: true,
	}}

	checkChanges(t, versionsFile, "a: 1\nb: 2\n", []change{
		{"a floor raises a value of the block", aRaised, floor, owned, true},
		{"a floor adds a value to the block", "a: 1\nb: 2\nc: 1\n", floor, owned, false},
		{"a floor drops a value of the block", "a: 1\n", floor, owned, false},
	})
}

// A floor owns nothing, so it conflicts with no owner, but a value it floors
// must have one.
func TestFloorConflicts(t *testing.T) {
	read := func(string) (string, error) { return "a: 1\nb: 2\n", nil }

	for _, tc := range []struct {
		name   string
		claims []claim
		want   string
	}{{
		name:   "a floor beside the owner",
		claims: []claim{{ownerGen, versionsOwner}, {floorGen, versionsFloor}},
	}, {
		name:   "two floors beside the owner",
		claims: []claim{{ownerGen, versionsOwner}, {floorGen, versionsFloor}, {otherGen, versionsFloor}},
	}, {
		name:   "a floor alone",
		claims: []claim{{floorGen, versionsFloor}},
		want: "floor floors the version a of versions.txt, which no output owns\n" +
			"floor floors the version b of versions.txt, which no output owns",
	}, {
		name:   "two owners",
		claims: []claim{{ownerGen, versionsOwner}, {otherGen, versionsOwner}},
		want: "owner and other both own the version a of versions.txt\n" +
			"owner and other both own the version b of versions.txt",
	}} {
		t.Run(tc.name, func(t *testing.T) {
			err := conflicts(map[string][]claim{versionsFile: tc.claims}, read)

			got := ""
			if err != nil {
				got = err.Error()
			}

			if got != tc.want {
				t.Errorf("conflicts = %q, want %q", got, tc.want)
			}
		})
	}
}

// A generator's check of its own change, which sees no other declaration,
// lets a floor raise a value without finding its owner, and still holds it to
// rising; the full check, given only the floor's declaration, refuses the
// raise, so what the check sees comes from the call, not from how many
// declarations it is given.
func TestFloorCheckOwn(t *testing.T) {
	floorOnly := Declarations{floorGen: {Outputs: []declaration.Output{versionsFloor}}}
	from := tree.Files{versionsFile: "a: 1\nb: 2\n"}

	for _, tc := range []struct {
		name  string
		check func(Declarations, context.Context, string, tree.Changes) error
		to    string
		ok    bool
	}{
		{"its own check of a raise", Declarations.CheckOwn, aRaised, true},
		{"its own check of a lowering", Declarations.CheckOwn, "a: 0\nb: 2\n", false},
		{"its own check of an added value", Declarations.CheckOwn, "a: 1\nb: 2\nc: 1\n", false},
		{"the full check of a raise no other owns", Declarations.Check, aRaised, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			to := tree.Files{versionsFile: tc.to}

			err := tc.check(floorOnly, t.Context(), floorGen, tree.Diff{From: from, To: to})
			if (err == nil) != tc.ok {
				t.Errorf("err = %v, want ok %v", err, tc.ok)
			}
		})
	}
}
