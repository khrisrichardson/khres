// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// The stand-ins of the tests' discoveries: the files a list names, the files
// of which a reader holds the first line, and a collection.
const (
	listed = "selection:listed"
	headed = "selection:headed"
	groups = "selection:groups"
	broken = "selection:broken"
	shards = "selection:shards"
)

// The files of the tests' workspace.
const (
	list      = "list.txt"
	listedOne = "one.txt"
	listedTwo = "two.txt"
	headedOne = "headed/one.txt"
	groupOne  = "groups/one.txt"
	groupTwo  = "groups/two.txt"
	member    = "member.txt"
	plain     = "plain/a.txt"
	codeFile  = "src/plain/main.go"
	unread    = "unread.txt"
)

// The checks of the tests' workspace, each in a module of its own.
const (
	groupsCheck = "groups/check"
	headedCheck = "headed/check"
	listedCheck = "listed/check"
	logCheck    = "log/check"
	plainCheck  = "plain/check"
)

// register registers the tests' discoveries, once however often the tests run.
var register = sync.OnceFunc(func() {
	discovery.Register(&discovery.Discovery{
		StandsIn: listed, From: []string{list},
		Find: func(ctx context.Context, source tree.Tree) ([]string, error) {
			return linesOf(ctx, source, list)
		},
	})
	discovery.Register(&discovery.Discovery{
		StandsIn: headed, From: []string{"headed/*.txt"},
		Find: func(ctx context.Context, source tree.Tree) ([]string, error) {
			return source.Matching(ctx, []string{"headed/*.txt"})
		},
		Holds: func(ctx context.Context, source tree.Tree, files []string) (map[string]string, error) {
			held := map[string]string{}

			for _, file := range files {
				lines, err := linesOf(ctx, source, file)
				if err != nil {
					return nil, err
				}

				held[file] = lines[0]
			}

			return held, nil
		},
	})
	// This one and the next fail on a tree whose file unread says so.
	discovery.Register(&discovery.Discovery{
		StandsIn: broken, From: []string{unread},
		Find: func(ctx context.Context, source tree.Tree) ([]string, error) {
			return nil, brokenBy(ctx, source, "found")
		},
	})
	discovery.Register(&discovery.Discovery{
		StandsIn: shards, From: []string{member}, Within: []string{plain, unread},
		Items: func(ctx context.Context, source tree.Tree) (map[string][]string, error) {
			return map[string][]string{plain: {plain}, member: {member}},
				brokenBy(ctx, source, "items")
		},
	})
	// Each item is a file, which reads itself and each file it names.
	discovery.Register(&discovery.Discovery{
		StandsIn: groups, From: []string{"groups/*.txt"}, Within: []string{"*.txt"},
		Items: func(ctx context.Context, source tree.Tree) (map[string][]string, error) {
			files, err := source.Matching(ctx, []string{"groups/*.txt"})
			if err != nil {
				return nil, err
			}

			items := map[string][]string{}

			for _, file := range files {
				names, err := linesOf(ctx, source, file)
				if err != nil {
					return nil, err
				}

				items[file] = append([]string{file}, names...)
			}

			return items, nil
		},
	})
})

// errBroken is what a file from before a change does to a discovery of it.
var errBroken = errors.New("broken")

// brokenBy returns an error when the file unread of source says how.
func brokenBy(ctx context.Context, source tree.Tree, how string) error {
	if lines, err := linesOf(ctx, source, unread); err != nil || !slices.Contains(lines, how) {
		return err
	}

	return errBroken
}

// linesOf returns the lines of file in source.
func linesOf(ctx context.Context, source tree.Tree, file string) ([]string, error) {
	contents, err := source.Contents(ctx, file)

	return strings.Fields(contents), err
}

// same reports whether a and b are the same check, affected through the same
// files, with the same items: no Keys is every item, which an empty one is not.
func same(a, b Planned) bool { //nolint:gocritic // slices.EqualFunc hands it two.
	return a.Name == b.Name && slices.Equal(a.Reasons, b.Reasons) &&
		slices.Equal(a.Keys, b.Keys) && (a.Keys == nil) == (b.Keys == nil)
}

// TestSelected checks which checks a change affects, and through which files:
// one for each way a check may read the workspace, and no other.
func TestSelected(t *testing.T) {
	register()

	workspace := tree.Files{
		list: listedOne, listedOne: "1", listedTwo: "1",
		headedOne: "head\ntail",
		groupOne:  member, groupTwo: "", member: "1",
		plain: "1", codeFile: "1", unread: "1",
	}
	checks := ownership.Declarations{
		groupsCheck: {Collection: groups},
		headedCheck: {Inputs: []string{headed}},
		listedCheck: {Inputs: []string{listed}},
		logCheck:    {History: true, Inputs: []string{"none.txt"}},
		plainCheck:  {Inputs: []string{"plain/*.txt", "part/**", "!part/*.out"}},
	}
	code := map[string][]string{}

	for name := range checks {
		// Every check is built from its module's code, so none reads nothing.
		module, _, _ := strings.Cut(name, "/")
		code[name] = []string{"src/" + module + "/**", "!**/*.gen"}
	}

	log := Planned{Name: logCheck}

	for name, tc := range map[string]struct {
		// edits are the files the change writes, or removes where empty.
		edits map[string]string
		want  []Planned
	}{
		"nothing": {},
		"a file no check reads": {
			map[string]string{unread: "2"}, []Planned{log},
		},
		"a file a pattern names": {
			map[string]string{plain: "2"}, []Planned{log, {Name: plainCheck, Reasons: []string{plain}}},
		},
		"a file added that a pattern names": {
			map[string]string{"plain/b.txt": "1"},
			[]Planned{log, {Name: plainCheck, Reasons: []string{"plain/b.txt"}}},
		},
		"a file removed that a pattern names": {
			map[string]string{plain: ""}, []Planned{log, {Name: plainCheck, Reasons: []string{plain}}},
		},
		"a directory of a check's code, whose files that leaves out": {
			map[string]string{"src/plain/new/c.gen": "1"}, []Planned{{Name: logCheck}},
		},
		"a file a check leaves out of what it reads": {
			map[string]string{"part/c.out": "1"}, []Planned{{Name: logCheck}},
		},
		"a file beside one a check leaves out": {
			map[string]string{"part/c.out": "1", "part/c.txt": "1"},
			[]Planned{log, {Name: plainCheck, Reasons: []string{"part/c.txt"}}},
		},
		"a check's own code": {
			map[string]string{codeFile: "2"},
			[]Planned{log, {Name: plainCheck, Reasons: []string{codeFile}}},
		},
		"a file a discovery finds": {
			map[string]string{listedOne: "2"},
			[]Planned{{Name: listedCheck, Reasons: []string{listedOne}}, log},
		},
		"a file no discovery finds": {
			map[string]string{listedTwo: "2"}, []Planned{log},
		},
		"what a discovery finds, and no file it found": {
			map[string]string{list: listedOne + "\n" + listedTwo},
			[]Planned{{Name: listedCheck}, log},
		},
		"a file a discovery did not find before": {
			map[string]string{list: listedOne + "\n" + listedTwo, listedTwo: "2"},
			[]Planned{{Name: listedCheck, Reasons: []string{listedTwo}}, {Name: logCheck}},
		},
		"a file a discovery finds no longer": {
			map[string]string{list: listedTwo, listedOne: ""},
			[]Planned{{Name: listedCheck, Reasons: []string{listedOne}}, log},
		},
		"what a discovery reads, and not what it finds": {
			map[string]string{list: listedOne + "\n"}, []Planned{log},
		},
		"the part of a file a check holds": {
			map[string]string{headedOne: "changed\ntail"},
			[]Planned{{Name: headedCheck}, log},
		},
		"another part of that file": {
			map[string]string{headedOne: "head\nchanged"}, []Planned{log},
		},
		"a file one item reads": {
			map[string]string{member: "2"},
			[]Planned{{Name: groupsCheck, Keys: []string{groupOne}, Reasons: []string{member}}, log},
		},
		"every item": {
			map[string]string{groupOne: member + "\n", groupTwo: member},
			[]Planned{{Name: groupsCheck, Reasons: []string{groupOne, groupTwo}}, log},
		},
		"an item removed": {
			map[string]string{groupOne: ""}, []Planned{log},
		},
	} {
		t.Run(name, func(t *testing.T) {
			after := maps.Clone(workspace)

			for file, contents := range tc.edits {
				if after[file] = contents; contents == "" {
					delete(after, file)
				}
			}

			got, err := selected(t.Context(), tree.Diff{From: workspace, To: after}, checks, code)
			if err != nil {
				t.Fatal(err)
			}

			if !slices.EqualFunc(got, tc.want, same) {
				t.Errorf("selected = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestSelectedFails checks that a check whose discovery or collection no package
// registers is an error, not a check left out.
func TestSelectedFails(t *testing.T) {
	change := tree.Diff{From: tree.Files{unread: "1"}, To: tree.Files{unread: "2"}}

	for name, f := range map[string]model.Files{
		"discovery":  {Inputs: []string{"selection:none"}},
		"collection": {Collection: "selection:none"},
	} {
		got, err := selected(t.Context(), change, ownership.Declarations{"m/check": f},
			map[string][]string{"m/check": {codeFile}})
		if err == nil {
			t.Errorf("%s: selected = %+v, want an error", name, got)
		}
	}
}

// A discovery that fails on the files from before a change says nothing of what the change
// affects, so each check it would decide is planned, with why: every one, or for a
// collection's items its own alone. After the change it is an error.
func TestSelectedRepaired(t *testing.T) {
	register()

	const items = "m/items"

	checks := ownership.Declarations{
		settingCheck: {Inputs: []string{broken}}, items: {Collection: shards},
		plainCheck: {Inputs: []string{plain}},
	}
	code := map[string][]string{
		settingCheck: {codeFile}, items: {codeFile}, plainCheck: {codeFile},
	}
	good := tree.Files{unread: "1", plain: "1", member: "1"}

	for how, want := range map[string][]string{
		"found": {settingCheck, items, plainCheck}, "items": {items},
	} {
		bad := tree.Files{unread: how, plain: "1", member: "1"}

		got, err := selected(t.Context(), tree.Diff{From: bad, To: good}, checks, code)
		if err != nil {
			t.Fatalf("%s: %v", how, err)
		}

		var names []string

		for _, p := range got {
			if p.Unread != "" && p.Keys == nil {
				names = append(names, p.Name)
			}
		}

		if !slices.Equal(names, want) {
			t.Errorf("%s: selected = %+v, want %q whole, with why", how, got, want)
		}

		if report := unguardedReport([]string{unread}, got, checks); report.Unread == "" {
			t.Errorf("%s: unguardedReport = %+v, want why it is not known", how, report)
		}

		if got, err := selected(t.Context(), tree.Diff{From: good, To: bad}, checks, code); err == nil {
			t.Errorf("%s: selected = %+v after the change, want an error", how, got)
		}
	}
}

// A selection that is stopped fails, whatever it was reading.
func TestSelectedStopped(t *testing.T) {
	register()

	ctx, stop := context.WithCancel(t.Context())
	stop()

	for how, f := range map[string]model.Files{
		"found": {Inputs: []string{broken}}, "items": {Collection: shards},
	} {
		change := tree.Diff{From: tree.Files{unread: how}, To: tree.Files{unread: "1"}}

		got, err := selected(ctx, change, ownership.Declarations{plainCheck: f},
			map[string][]string{plainCheck: {codeFile}})
		if err == nil {
			t.Errorf("%s: selected = %+v, want an error", how, got)
		}
	}
}
