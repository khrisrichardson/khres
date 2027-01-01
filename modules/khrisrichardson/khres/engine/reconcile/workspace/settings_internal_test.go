// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// settingCheck is a check of the module the cases below set.
const settingCheck = "m/check"

// A setting of dagger.toml gives a check what no declaration of its module can name, so a
// change to that affects each check of the module, whether it declares what else it reads
// or that it reads nothing, and no other module's.
func TestSelectedBySettings(t *testing.T) {
	const (
		head     = "[modules.m]\nsource = \"m\"\n\n[modules.m.settings]\n"
		inSrc    = "src/a.txt"
		beside   = "srcs/a.txt"
		marked   = "[x]/a.txt"
		declared = "m/declared"
		planted  = "m/planted"
		on       = "on = true"
		src      = `source = "src"`
	)

	checks := ownership.Declarations{
		declared: {Inputs: []string{plain}}, planted: {}, plainCheck: {},
	}

	// Every check is built from its module's code, so none reads nothing.
	code := map[string][]string{}
	for name := range checks {
		code[name] = []string{codeFile}
	}

	for name, tc := range map[string]struct {
		// set is what dagger.toml sets m before the change, and reset what it is after,
		// where that is another.
		set, reset string
		edited     string
		removed    string
		want       string
		every      bool
	}{
		"a file in it":             {set: `source = "./src"`, edited: inSrc, want: inSrc},
		"a file beside it":         {set: `source = "./src"`, edited: beside},
		"a file":                   {set: `policy = "src/a.txt"`, edited: inSrc, want: inSrc},
		"a file's address":         {set: `policy = "file://src/a.txt"`, edited: inSrc, want: inSrc},
		"a list":                   {set: `of = [1, "src"]`, edited: inSrc, want: inSrc},
		"the whole workspace":      {set: `source = "."`, edited: unread, want: unread},
		"the workspace's root":     {set: `source = "./"`, edited: unread, want: unread},
		"a pattern's characters":   {set: `source = "[x]"`, edited: marked, want: marked},
		"what a pattern matches":   {set: `source = "[x]"`, edited: "x/a.txt"},
		"a file it removes":        {set: src, removed: inSrc, want: inSrc},
		"a file removed beside it": {set: src, removed: beside},
		"a name in another case":   {set: `SOURCE = "src"`, edited: inSrc, want: inSrc},
		"what a module makes":      {set: `source = "dag://n/build"`, edited: unread, every: true},
		"what is elsewhere":        {set: `source = "https://src/a.txt"`, edited: inSrc},
		"nothing of it":            {set: "source = \"\"\non = true", edited: inSrc},
		"another value":            {set: on, reset: "on = false", want: model.Config},
		"a value more":             {reset: on, want: model.Config},
		"a value less":             {set: on, reset: "# None.", want: model.Config},
		"no other value":           {set: on, reset: on + " # Still."},
		"a file a value more names": {
			reset: src, edited: inSrc, want: model.Config + " " + inSrc,
		},
		"a file a value less names": {
			set: src, reset: "# None.", edited: inSrc, want: model.Config + " " + inSrc,
		},
	} {
		t.Run(name, func(t *testing.T) {
			from := tree.Files{
				model.Config: head + tc.set, inSrc: "1", beside: "1", unread: "1", marked: "1",
			}

			to := maps.Clone(from)
			if tc.reset != "" {
				to[model.Config] = head + tc.reset
			}

			if tc.edited != "" {
				to[tc.edited] = "2"
			}

			delete(to, tc.removed)

			got, err := selected(t.Context(), tree.Diff{From: from, To: to}, checks, code)
			if err != nil {
				t.Fatal(err)
			}

			var want []Planned
			if why := strings.Fields(tc.want); len(why) > 0 || tc.every {
				want = []Planned{{Name: declared, Reasons: why}, {Name: planted, Reasons: why}}
			}

			if !slices.EqualFunc(got, want, same) {
				t.Errorf("selected = %+v, want %+v", got, want)
			}
		})
	}
}

// A file that a setting gives a check is one that a check narrower than the whole tree
// reads. A check that every change affects says that of no file.
func TestUnguardedBySettings(t *testing.T) {
	const head = "[modules.m.settings]\nsource = "

	checks := ownership.Declarations{settingCheck: {}}
	code := map[string][]string{settingCheck: {codeFile}}

	for setting, want := range map[string][]string{
		`"plain"`: {unread}, `"dag://n/build"`: {plain, unread},
	} {
		change := tree.Diff{
			From: tree.Files{model.Config: head + setting, plain: "1", unread: "1"},
			To:   tree.Files{model.Config: head + setting, plain: "2", unread: "2"},
		}

		planned, err := selected(t.Context(), change, checks, code)
		if err != nil || len(planned) != 1 {
			t.Fatalf("%s: selected = %+v, %v, want the check", setting, planned, err)
		}

		got := unguardedPaths([]string{plain, unread}, planned, checks)
		if !slices.Equal(got, want) {
			t.Errorf("%s: unguardedPaths = %q, want %q", setting, got, want)
		}
	}
}

// TestSelectedMalformedSettings checks that a dagger.toml whose settings cannot be read, at
// either end of a change, fails the selection: what it gives a check is not known.
func TestSelectedMalformedSettings(t *testing.T) {
	good := tree.Files{model.Config: "[modules.m]\n"}

	for name, config := range map[string]string{
		"no TOML":               "[modules",
		"settings of no table":  "[modules.m]\nsettings = \"src\"\n",
		"settings that are two": "[modules.m.settings]\n[modules.m.settings]\n",
	} {
		bad := tree.Files{model.Config: config}

		for _, change := range []tree.Diff{{From: bad, To: good}, {From: good, To: bad}} {
			checks := ownership.Declarations{plainCheck: {}}

			got, err := selected(t.Context(), change, checks, nil)
			if err == nil {
				t.Errorf("%s: selected = %+v, want an error", name, got)
			}
		}
	}
}
