// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package ownership

import (
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// A generator claims a file by one part, or by parts that markers set apart. Conflicts
// refuses a declaration of anything else as the tree stands, and Check and CheckOwn
// refuse it whatever a run changed.
func TestSeveralParts(t *testing.T) {
	const (
		generator = "g"
		setsTOML  = "a.toml"
		twoFields = "g claims a.yaml by several parts, Field(a) and Field(b)"
	)

	source := tree.Files{
		ownedYAML: "a: 1\n# BEGIN r\nb: 1\n# END r\n", setsTOML: "a = 1\nb = 1\n",
		ownedReadme: fixtures[ownedReadme], wholeFile: "1\n",
	}
	of := func(file string, part model.Part) model.Output {
		return model.Output{Kind: model.Shared, Paths: []string{file}, Part: part}
	}
	floor := of(ownedYAML, model.Field("b"))
	floor.Floor = true

	const yamlFiles = "*.yaml"

	for _, tc := range []struct {
		name    string
		outputs []model.Output
		// want is what the refusal names, or empty for none.
		want string
	}{
		{"two fields", []model.Output{
			of(ownedYAML, model.Field("a")), of(ownedYAML, model.Field("b")),
		}, twoFields},
		{"a field and a region", []model.Output{
			of(ownedYAML, model.Field("a")), of(ownedYAML, model.LineCommentRegions("#", "r")),
		}, "g claims a.yaml by several parts, Field(a) and LineCommentRegions(#, r)"},
		{"a region and a field", []model.Output{
			of(ownedYAML, model.LineCommentRegions("#", "r")), of(ownedYAML, model.Field("a")),
		}, "g claims a.yaml by several parts, LineCommentRegions(#, r) and Field(a)"},
		{"a file and a glob that takes it in", []model.Output{
			of(yamlFiles, model.Field("a")), of(ownedYAML, model.Field("b")),
		}, twoFields},
		{"two parts of TOML keys", []model.Output{
			of(setsTOML, model.TOMLKeys("a")), of(setsTOML, model.TOMLKeys("b")),
		}, "g claims a.toml by several parts, TOMLKeys(a) and TOMLKeys(b)"},
		{"one part of two TOML keys", []model.Output{
			of(setsTOML, model.TOMLKeys("a", "b")),
		}, ""},
		{"parts of two files", []model.Output{
			of(ownedYAML, model.Field("a")), of(setsTOML, model.TOMLKeys("a")),
		}, ""},
		{"parts marked in two ways", []model.Output{
			of(ownedReadme, model.Regions("one")), of(ownedReadme, model.Regions("two")),
			of(ownedReadme, model.LineCommentRegions("#")),
		}, ""},
		{"marked parts of a file, and a field of another", []model.Output{
			of(ownedReadme, model.Regions("one")), of(ownedReadme, model.Regions("two")),
			of(ownedYAML, model.Field("a")),
		}, ""},
		{"a field and what claims nothing in the file", []model.Output{
			of(ownedYAML, model.Field("a")), of(ownedYAML, model.Seed()), of(ownedYAML, model.Cleanup()),
		}, ""},
		{"a field and a floor", []model.Output{
			of(ownedYAML, model.Field("a")), floor,
		}, twoFields},
		{"parts of a file it normalizes", []model.Output{
			of(ownedYAML, model.Field("a")), floor, of(yamlFiles, model.Layout()),
		}, ""},
		{"parts of a file it writes whole", []model.Output{
			of(ownedYAML, model.Field("a")), of(ownedYAML, model.Field("b")),
			{Kind: model.Exclusive, Paths: []string{yamlFiles}},
		}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := Declarations{generator: {Outputs: tc.outputs}}

			judge := func(how, got string) {
				t.Helper()

				if tc.want == "" && strings.Contains(got, "several parts") ||
					tc.want != "" && !strings.HasPrefix(got, tc.want+": declare one part of it") {
					t.Errorf("%s = %q, want %q", how, got, tc.want)
				}
			}

			_, found, err := g.Conflicts(t.Context(), source)
			if err != nil {
				t.Fatal(err)
			}

			var all []string
			for _, c := range found {
				all = append(all, c.Message)
			}

			judge("Conflicts", strings.Join(all, "\n"))

			// Check refuses it when the run changed nothing, when it wrote the files, and
			// when it removed them.
			for how, cs := range map[string]tree.Diff{
				"nothing changed": {From: source, To: source},
				"files written":   {From: tree.Files{}, To: source},
				"files removed":   {From: source, To: tree.Files{}},
			} {
				judge("Check, "+how, message(g.Check(t.Context(), generator, cs)))
				judge("CheckOwn, "+how, message(g.CheckOwn(t.Context(), generator, cs)))
			}
		})
	}
}

// message returns err's message, or nothing for none.
func message(err error) string {
	if err == nil {
		return ""
	}

	return err.Error()
}
