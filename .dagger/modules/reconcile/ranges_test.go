// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"reflect"
	"slices"
	"testing"
	"unicode"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/module"
	"github.com/khrisrichardson/khres/modules/golang/vuln/pkg/vex"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm/document"
)

// sample is a part of a kind, and a file it owns values of.
type sample struct {
	part     model.Part
	contents string
}

// goMod is a go.mod with a value of each kind of part of one.
const goMod = `module example.com/m

go 1.27

require (
	example.com/a v1.2.3
	example.com/x-v1.2.0 v1.2.0
	example.com/b v0.4.0 // indirect
)

require example.com/c v0.5.0

replace example.com/a => example.com/a v1.2.4

// The workspace's own modules, which are not published: each builds from its
// source here.
replace (
	// This one first.
	example.com/d => ../d
	example.com/e => ./e // beside it
)

replace example.com/f => ../f
`

// samples returns a sample of each kind of part that owns values, by the name of its
// constructor.
func samples() map[string]sample {
	return map[string]sample{
		"Regions": {
			model.Regions(),
			"Before.\n<!-- BEGIN a -->\nOne.\nTwo.\n<!-- END a -->\n" +
				"After.\n<!-- BEGIN b -->\n<!-- END b -->\n",
		},
		"LineCommentRegions": {
			model.LineCommentRegions("#", "a"), "x 1\n# BEGIN a\ny 2\n# END a\n# BEGIN b\nz 3\n# END b\n",
		},
		"Field": {
			model.Field("a", "b:x"),
			"a:\n  \"b:x\": # why\n    - one: 1\n    - two\n  c: 3\nd: 4\n---\na: {'b:x': 5}\n---\nb: 6\n",
		},
		"FieldOfKind": {
			document.FieldOfKind("v1", "K", "a"),
			"apiVersion: v1\nkind: J\na: 1\n---\napiVersion: v1\nkind: K\na:\n  b: 2\nc: 3\n---\nkind: K\n",
		},
		"TOMLKeys": {
			model.TOMLKeys("t.*.a", `t."x.y".b`, "u.v.a", "w", "y.z", "i.k"),
			"top = 1\ni = {k = 3}\n[t.one]\na = 2 # two\nb = 3\n# Next.\n" +
				"[t.\"x.y\"]\n\"a\" = [\n  4,\n  5,\n]\nb = \"six\"\n" +
				"[u]\nv.a = 7\n[w]\nc = 9\n[y]\nz.d = 1\ne = 2\n",
		},
		"GoRequires":        {module.GoRequires(), goMod},
		"GoReplaces":        {module.GoReplaces(), goMod},
		"WorkspaceReplaces": {module.WorkspaceReplaces(), goMod},
		"SourceSetters": {
			pins.SourceSetters(),
			"é: \"v1.2.3-abc\" # kpt-set: v${https://github.com/a/a.git}-${dagger.toml}\n" +
				"b: 7.8-9 # kpt-set: ${https://github.com/c/c.git}-${https://github.com/d/d.git}\n" +
				"  - image: 4.5 # kpt-set: ${https://github.com/b/b.git}\nplain: 6\n",
		},
		"GoPins": {
			pins.GoPins(),
			"package a\n\n// é\nconst (\n\tgit = \"2.56.1-r4\" // pin: pkg:apk/wolfi/git\n" +
				"\tb = `ghcr.io/a/b:v1` // pin: pkg:oci/b?repository_url=ghcr.io/a/b\n\tc = \"plain\"\n)\n",
		},
		"FileSetters": {
			pins.FileSetters("dagger.toml"),
			"a: v1.2.3-abc # kpt-set: v${https://github.com/a/a.git}-${dagger.toml}\n" +
				"b: 'def' # kpt-set: ${dagger.toml}\n",
		},
		"Statements": {
			vex.Statements(),
			"{\n  \"@context\": \"https://openvex.dev/ns/v0.2.0\",\n  \"@id\": \"one\",\n" +
				"  \"version\": 2,\n  \"statements\": [{\"status\": \"fixed\"}],\n  \"author\": \"me\",\n" +
				"  \"last_updated\": \"2026-12-25T00:00:00Z\"\n}\n",
		},
	}
}

// fixed returns the values of the samples that have no range, by the name of the part's
// constructor: those its owner may not change where they are, such as a TOML table,
// whose keys are not its owner's, or a key of an inline table, whose line sets the table.
func fixed() map[string][]string {
	return map[string][]string{"TOMLKeys": {"i.k", "w", "y.z"}}
}

// TestRanges checks, for every kind of part this module reads a declaration of,
// that what it owns of a file is where its ranges say: that each value has one, but
// for those its owner may not change where they are, that no letter or digit
// outside them may change, and that any inside them may. A kind with no sample here
// fails, so none of this repository's gives values with no ranges.
func TestRanges(t *testing.T) {
	t.Parallel()

	all := samples()

	for _, key := range model.RegisteredParts() {
		constructor, _ := model.RegisteredPart(key)

		s, ok := all[key.Name]
		if !ok {
			// The constructors with no sample take no argument.
			if constructor.Type().NumIn() == 0 {
				part, _ := reflect.TypeAssert[model.Part](constructor.Call(nil)[0])
				if part.Normalizes() || part.Lifecycle() {
					continue
				}
			}

			t.Errorf("%s owns values, and has no sample", key)

			continue
		}

		was, err := s.part.Mask(s.contents)
		if err != nil {
			t.Fatalf("%s: %v", key, err)
		}

		if len(was.Values) == 0 {
			t.Errorf("%s owns nothing of its sample", key)
		}

		for _, v := range was.Values {
			ranged := slices.ContainsFunc(was.Ranges, func(r model.Range) bool { return r.Name == v.Name })
			if ranged == slices.Contains(fixed()[key.Name], v.Name) {
				t.Errorf("%s: the value %s has a range: %v", key, v.Name, ranged)
			}
		}

		for _, r := range was.Ranges {
			if !slices.ContainsFunc(was.Values, func(v model.Value) bool { return v.Name == r.Name }) {
				t.Errorf("%s: the range %+v is of no value", key, r)
			}
		}

		checkEdits(t, key.Name, s, was)
	}
}

// checkEdits checks that each edit of one letter or digit of s, which was is masked,
// is one its part may make just when it is inside a range.
func checkEdits(t *testing.T, name string, s sample, was model.Masked) {
	t.Helper()

	for at, c := range s.contents {
		if !unicode.IsLetter(c) && !unicode.IsDigit(c) {
			continue
		}

		to := "8"
		if c == '8' {
			to = "7"
		}

		after := s.contents[:at] + to + s.contents[at+len(string(c)):]
		inside := slices.ContainsFunc(was.Ranges, func(r model.Range) bool {
			return r.From <= at && at < r.To
		})

		is, err := s.part.Mask(after)
		may := err == nil && is.Text == was.Text

		if may && !inside {
			t.Errorf("%s may change %q at byte %d, outside its ranges:\n%s", name, c, at, after)
		}

		// An edit that leaves no such value, such as one of a version's v, is no
		// edit of the value.
		if !may && inside && err == nil && len(is.Values) == len(was.Values) {
			t.Errorf("%s may not change %q at byte %d, inside its ranges:\n%s", name, c, at, after)
		}
	}
}
