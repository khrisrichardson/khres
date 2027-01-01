// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package marked

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/google/osv.dev/pkg/osv"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/advisories"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
)

// python is an ecosystem whose versions are an r and a number, which are no semantic ones, and
// pythonTool a package of it.
const (
	python     = "PyPI"
	pythonTool = "my-tool"
)

// Versions of pythonTool, in order, and one from before they were written so.
const (
	ninth, tenth, early  = "r9", "r10", "r14"
	stable, newest, past = "r15", "r20", "older than r"
)

// counted orders the versions of python: r9 is below r10.
func counted(a, b string) (int, error) {
	var of [2]int

	for i, version := range []string{a, b} {
		number, ok := strings.CutPrefix(version, "r")

		n, err := strconv.Atoi(number)
		if err != nil || !ok {
			return 0, fmt.Errorf("%q is no r and a number", version)
		}

		of[i] = n
	}

	return cmp.Compare(of[0], of[1]), nil
}

// ordered is python, whose registry has a withdrawn r12 and a pre-release r14.
var ordered = OSV{
	Ecosystem: python, Order: counted,
	Packages: func(pin *marker.Pin) (string, bool) {
		return strings.CutPrefix(pin.Purl, "pkg:pypi/")
	},
	Releases: func(context.Context, string) ([]Release, error) {
		return []Release{
			{Version: ninth},
			{Version: past},
			{Version: "r16"},
			{Version: tenth},
			{Version: "r12", Withdrawn: true},
			{Version: early, Early: true},
			{Version: stable},
			{Version: newest, Withdrawn: true},
		}, nil
	},
}

// A version that a record names and the order can't read is said, and no other.
func TestUnread_Ordered(t *testing.T) {
	affected := osv.Affected{Versions: []string{ninth, past}}
	affected.Package.Name = pythonTool

	unnamed := osv.Affected{Package: affected.Package}

	section, err := json.Marshal(Section{Vulnerabilities: []*osv.Vulnerability{
		{ID: "PYSEC-1", Affected: []osv.Affected{affected}},
		{ID: "OSV-2", Affected: []osv.Affected{unnamed}},
	}})
	if err != nil {
		t.Fatal(err)
	}

	said, err := ordered.Unread(section)
	none := pythonTool + " (no version named) of OSV-2"

	if want := []string{pythonTool + " " + past + " of PYSEC-1", none}; err != nil ||
		!slices.Equal(said, want) {
		t.Errorf("Unread = %q, %v; want %q", said, err, want)
	}

	semantic := ordered
	semantic.Order = nil

	if said, err = semantic.Unread(section); err != nil ||
		!slices.Equal(said, []string{none}) {
		t.Errorf("Unread of semantic versions = %q, %v; want %q alone", said, err, none)
	}

	if said, err = ordered.Unread(json.RawMessage("[]")); err == nil {
		t.Errorf("Unread of no section = %q; want an error", said)
	}
}

// A fix is a release that is neither withdrawn nor a pre-release, by the ecosystem's order.
func TestRelease_Ordered(t *testing.T) {
	releases, _ := ordered.Releases(t.Context(), pythonTool)
	serves := ordered
	serves.TakesWithdrawn = true

	for _, c := range []struct {
		of        *OSV
		fix, want string
	}{
		{&ordered, tenth, tenth},
		{&ordered, "r12", stable},
		{&ordered, early, stable},
		{&ordered, "r11", ""},
		{&ordered, newest, ""},
		{&serves, newest, newest},
	} {
		if got, err := c.of.release(c.fix, releases); err != nil || got != c.want {
			t.Errorf("release of %s, taking withdrawn ones: %v = %q, %v; want %q",
				c.fix, c.of.TakesWithdrawn, got, err, c.want)
		}
	}

	if got, err := ordered.release("latest", releases); err == nil {
		t.Errorf("release of a fix that can't be read = %q; want an error", got)
	}

	// Two spellings of one version, as r015 is r15, are one release: the first one is taken.
	twice := []Release{{Version: stable}, {Version: "r015"}}
	if got, err := ordered.release(stable, twice); err != nil || got != stable {
		t.Errorf("release of %s, written twice = %q, %v; want %s", stable, got, err, stable)
	}

	only := []Release{{Version: early, Early: true}}
	if got, err := serves.release(early, only); err != nil || got != "" {
		t.Errorf("release of a pre-release, with no other = %q, %v; want none", got, err)
	}
}

// What is fetched of the ecosystem raises its pins by its order, and a pin that the order
// can't read is an error.
func TestRaise_Ordered(t *testing.T) {
	const line = "a: r9 # pin: pkg:pypi/my-tool\n"

	affected := vulnerable("1", python, pythonTool, since0("r12")...)
	affected.Affected[0].Versions = []string{ninth, past}

	section, err := ordered.trimmed(t.Context(), map[osv.Package][]*osv.Vulnerability{
		{Ecosystem: python, Name: pythonTool}: {affected},
	}, map[string][]string{pythonTool: {ninth}})
	if err != nil {
		t.Fatal(err)
	}

	named := section.Vulnerabilities[0].Affected[0].Versions
	if want := []string{past}; !slices.Equal(named, want) {
		t.Errorf("the section names %q; want %q, which no range has", named, want)
	}

	encoded, err := json.Marshal(section)
	if err != nil {
		t.Fatal(err)
	}

	raised := func(contents string) (string, error) {
		got, _, err := ordered.RaiseWithin(t.Context(), encoded,
			&advisories.File{Name: file, Contents: contents}, nil)

		return got, err
	}

	if got, err := raised(line); err != nil || got != strings.Replace(line, ninth, stable, 1) {
		t.Errorf("raised = %q, %v; want r15", got, err)
	}

	if got, err := raised(strings.Replace(line, ninth, "latest", 1)); err == nil ||
		!strings.Contains(err.Error(), `"latest" is no version of PyPI`) {
		t.Errorf("raised a pin of latest = %q, %v; want an error that names it", got, err)
	}
}

// What is left of a pin that no version frees, and what a record names, go by the order too: a
// record may write r10 as r010.
func TestRaise_OrderedHeld(t *testing.T) {
	const line = "a: r9 # pin: pkg:pypi/my-tool\n"

	names := func(version string) *osv.Vulnerability {
		v := vulnerable("3", python, pythonTool)
		v.Affected[0].Ranges, v.Affected[0].Versions = nil, []string{version}

		return v
	}
	below := vulnerable("1", python, pythonTool, since0(tenth)...)
	above := vulnerable("2", python, pythonTool, osv.Event{Introduced: tenth})
	trade := []advisories.Trade{{Version: tenth, Fixes: []string{"1"}, Has: []string{"2"}}}

	for name, c := range map[string]struct {
		known       []*osv.Vulnerability
		left, named []string
		trades      []advisories.Trade
		why         string
	}{
		"a trade": {
			known: []*osv.Vulnerability{below, above}, left: []string{"1"}, trades: trade,
		},
		"a version named": {
			known: []*osv.Vulnerability{names("r09")}, left: []string{"3"}, named: []string{"3"},
		},
		"a fix it refuses": {
			known: []*osv.Vulnerability{below, names("r010")}, left: []string{"1"}, why: "3 names",
		},
	} {
		section, err := json.Marshal(Section{Vulnerabilities: c.known})
		if err != nil {
			t.Fatal(err)
		}

		got, held, err := ordered.RaiseWithin(t.Context(), section,
			&advisories.File{Name: file, Contents: line}, nil)
		if err != nil || got != line || len(held) != 1 {
			t.Errorf("%s: raised = %q, %+v, %v; want the pin held", name, got, held, err)

			continue
		}

		if h := held[0]; !slices.Equal(h.Vulnerabilities, c.left) || !slices.Equal(h.Named, c.named) ||
			!reflect.DeepEqual(h.Trades, c.trades) || !strings.HasPrefix(h.Why, c.why) {
			t.Errorf("%s: held = %+v; want %+v", name, h, c)
		}
	}
}

// The order by which a floor may raise a pin, and a lookup judges an offer, is the one that
// the advisories go by, though no setter names a package of the ecosystem.
func TestRegisterOrder_Ordered(t *testing.T) {
	ordered.RegisterOrder()

	for contents, floor := range map[string]declaration.Part{
		"a: r9 # pin: pkg:pypi/my-tool\n":                          Floors[0].Part,
		"package a\n\nconst a = \"r9\" // pin: pkg:pypi/my-tool\n": Floors[1].Part,
	} {
		masked, err := floor.Mask(contents)
		if err != nil || len(masked.Values) != 1 {
			t.Fatalf("masked %+v, %v; want one value", masked, err)
		}

		name := masked.Values[0].Name
		if n, err := floor.Order(name, ninth, tenth); err != nil || n != -1 {
			t.Errorf("%s: r9 against r10 of %s = %d, %v; want it below", floor, name, n, err)
		}

		if n, err := floor.Order(name, ninth, "latest"); err == nil {
			t.Errorf("%s: r9 against latest = %d; want an error", floor, n)
		}
	}

	// What the ecosystem is asked about is a package as a pin has it, however it is written.
	RegisterOrder(func(pin *marker.Pin) (string, bool) { return "", pin.Purl == "pkg:github/o/r" })

	if _, ok := khrespins.OrderOf("pkg:github/O/R"); !ok {
		t.Error("a package written in capitals has no order")
	}

	if _, ok := khrespins.OrderOf("pkg:gem/my-tool"); ok {
		t.Error("a package of another ecosystem has its order")
	}
}
