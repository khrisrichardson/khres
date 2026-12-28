// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// The files a drawn workspace may hold besides those TestSelected's does.
const (
	headedTwo = "headed/two.txt"
	generated = "plain/deep/b.gen"
)

// drawn is a drawn workspace, before and after a change, and what its checks declare.
type drawn struct {
	before, after tree.Files
	checks        ownership.Declarations
	code          map[string][]string
}

// TestSelectedIsWhatIsAffected checks, over drawn workspaces, changes and checks, that
// the checks selected are those whose result the change may alter: each one that is
// handed anything else after it than before, and no other. The nightly run, which runs
// every check, holds the same of this repository's own.
func TestSelectedIsWhatIsAffected(t *testing.T) {
	register()

	seen := map[string]int{}

	rapid.Check(t, func(t *rapid.T) {
		for _, how := range judgeSelected(t) {
			seen[how]++
		}
	})

	t.Logf("checks by how they were selected: %v", seen)

	// Each way to be selected, and not to be, has to come up, or nothing holds it.
	for _, how := range []string{selectedNot, selectedWhole, selectedItems} {
		if seen[how] == 0 {
			t.Errorf("no check drawn was selected this way: %s", how)
		}
	}
}

// FuzzSelected checks that the checks selected are those the change affects, as
// TestSelectedIsWhatIsAffected does, on workspaces that go test's fuzzer finds.
func FuzzSelected(f *testing.F) {
	register()
	f.Fuzz(rapid.MakeFuzz(func(t *rapid.T) { judgeSelected(t) }))
}

// How a check was selected.
const (
	selectedNot   = "not"
	selectedWhole = "whole"
	selectedItems = "some items"
)

// judgeSelected draws a workspace and fails t unless selected returns the checks its
// change affects. It returns how each check was selected.
func judgeSelected(t *rapid.T) []string {
	d := draw(t)

	got, err := selected(t.Context(), tree.Diff{From: d.before, To: d.after}, d.checks, d.code)
	if err != nil {
		t.Fatal(err)
	}

	planned := map[string]Planned{}
	for _, p := range got {
		planned[p.Name] = p
	}

	hows := make([]string, 0, len(d.checks))

	for name := range d.checks {
		want, affected := d.affected(t, name)

		p, ok := planned[name]
		if ok != affected || !slices.Equal(p.Keys, want) || (p.Keys == nil) != (want == nil) {
			t.Fatalf("%s: selected = %v with the items %q, want %v with %q",
				name, ok, p.Keys, affected, want)
		}

		for _, file := range p.Reasons {
			was, before := d.before[file]
			is, after := d.after[file]

			if before == after && was == is {
				t.Fatalf("%s: selected for %s, which the change leaves alone", name, file)
			}
		}

		switch {
		case !ok:
			hows = append(hows, selectedNot)
		case p.Keys == nil:
			hows = append(hows, selectedWhole)
		default:
			hows = append(hows, selectedItems)
		}
	}

	return hows
}

// draw draws a workspace, a change of a few of its files, and checks of it.
func draw(t *rapid.T) drawn {
	d := drawn{
		before: tree.Files{},
		checks: ownership.Declarations{}, code: map[string][]string{},
	}

	files := []string{
		list, listedOne, listedTwo, member, headedOne, headedTwo, groupOne, groupTwo,
		plain, generated, codeFile, unread,
	}
	for _, file := range files {
		if file == list || rapid.Bool().Draw(t, "holds "+file) {
			d.before[file] = contentsOf(file).Draw(t, file)
		}
	}

	d.after = maps.Clone(d.before)

	for _, file := range rapid.SliceOfN(rapid.SampledFrom(files), 0, 3).Draw(t, "changed") {
		// The list is what a discovery reads, so it stays.
		if file != list && rapid.Bool().Draw(t, "removed") {
			delete(d.after, file)
		} else {
			d.after[file] = contentsOf(file).Draw(t, file+" after")
		}
	}

	patterns := rapid.SliceOfN(rapid.SampledFrom([]string{
		listed, headed, groups, "plain", "plain/**", "plain/*.txt", "*.txt", "**/*.txt",
		"**/*.gen", listedOne, "!**/*.gen", "!plain/deep/**", "!" + listedOne, "!headed/**",
	}), 0, 4)

	for i := range rapid.IntRange(1, 3).Draw(t, "checks") {
		name := fmt.Sprintf("m%d/check", i)
		f := model.Files{
			Inputs:  patterns.Draw(t, name+" reads"),
			History: rapid.IntRange(0, 9).Draw(t, name+" reads the history") == 9,
		}

		if rapid.Bool().Draw(t, name+" is of a collection") {
			f.Collection = groups
		}

		if rapid.Bool().Draw(t, name+" writes") {
			f.Outputs = []model.Output{{Paths: []string{generated}}}
		}

		d.checks[name] = f
		// Every check is built from some code.
		d.code[name] = []string{rapid.SampledFrom([]string{"src/plain/**", "src/other/**"}).
			Draw(t, name+" is built from")}
	}

	return d
}

// contentsOf returns what file may hold: names of files, for one that names them.
func contentsOf(file string) *rapid.Generator[string] {
	switch {
	case file == list || strings.HasPrefix(file, "groups/"):
		names := rapid.SliceOfNDistinct(
			rapid.SampledFrom([]string{listedOne, listedTwo, member}), 0, 2, rapid.ID[string])

		return rapid.Custom(func(t *rapid.T) string {
			return strings.Join(names.Draw(t, "names"), "\n")
		})
	case strings.HasPrefix(file, "headed/"):
		return rapid.SampledFrom([]string{"1\n1", "1\n2", "2\n1"})
	default:
		return rapid.SampledFrom([]string{"1", "2"})
	}
}

// affected reports whether the change alters what the check name is handed, and the
// items it does so for, sorted: nil for all of them, or for a check of none.
func (d *drawn) affected(t *rapid.T, name string) (items []string, affected bool) {
	f := d.checks[name]
	if d.handed(t, name, d.before) != d.handed(t, name, d.after) ||
		f.History && !maps.Equal(d.before, d.after) {
		return nil, true
	}

	if f.Collection == "" {
		return nil, false
	}

	was, is := itemsOf(d.before), itemsOf(d.after)

	for _, key := range slices.Sorted(maps.Keys(is)) {
		patterns, ok := was[key]
		if !ok || !slices.Equal(patterns, is[key]) ||
			read(t, d.before, patterns) != read(t, d.after, patterns) {
			items = append(items, key)
		}
	}

	if len(items) == len(is) {
		return nil, len(is) > 0
	}

	return items, len(items) > 0
}

// handed returns all that the check name is handed of source: what each discovery it
// reads finds, the part of each file one with Holds finds, and each file its patterns
// match, in the order declared, or that it is built from.
//
// It leaves out the files a discovery reads to find those, which a check is handed too:
// a change to one of them that alters nothing found affects no check, by design, since
// what a check examines is what was found.
func (d *drawn) handed(t *rapid.T, name string, source tree.Files) string {
	var (
		b        strings.Builder
		patterns []string
	)

	for _, input := range d.checks[name].Inputs {
		switch input {
		case listed:
			found := strings.Fields(source[list])
			patterns = append(patterns, found...)
			fmt.Fprintf(&b, "listed %q\n", found)
		case groups:
			items := itemsOf(source)
			for _, key := range slices.Sorted(maps.Keys(items)) {
				patterns = append(patterns, items[key]...)
				fmt.Fprintf(&b, "group %q\n", items[key])
			}
		case headed:
			for _, file := range []string{headedOne, headedTwo} {
				first, _, ok := strings.Cut(source[file], "\n")
				fmt.Fprintf(&b, "%s: %q, %v\n", file, first, ok)
			}
		default:
			patterns = append(patterns, input)
		}
	}

	for _, o := range d.checks[name].Outputs {
		patterns = append(patterns, o.Paths...)
	}

	return b.String() + read(t, source, patterns) + read(t, source, d.code[name])
}

// itemsOf returns the items of the collection groups in source, each with the files it
// reads: its own, and those it names.
func itemsOf(source tree.Files) map[string][]string {
	items := map[string][]string{}

	for _, file := range []string{groupOne, groupTwo} {
		if names, ok := source[file]; ok {
			items[file] = append([]string{file}, strings.Fields(names)...)
		}
	}

	return items
}

// read returns the files of source that patterns match, with what each holds.
func read(t *rapid.T, source tree.Files, patterns []string) string {
	if len(patterns) == 0 {
		return ""
	}

	files, err := source.Matching(context.Background(), patterns)
	if err != nil {
		t.Fatal(err)
	}

	var b strings.Builder
	for _, file := range files {
		fmt.Fprintf(&b, "%s: %q\n", file, source[file])
	}

	return b.String()
}
