// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package ownership

import (
	"flag"
	"fmt"
	"log"
	"maps"
	"os"
	"path"
	"slices"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// The files the property tests draw, and the globs that take them in.
const (
	aMarkdown     = "a.md"
	bMarkdown     = "b.md"
	aTOML         = "a.toml"
	plainFile     = "c.txt"
	markdownFiles = "*.md"
	yamlFiles     = "*.yaml"
	tomlFiles     = "*.toml"
	everyFile     = "**"
	regionOne     = "one"
	regionTwo     = "two"
)

// TestMain has the property tests try the same cases on every run, unless a flag says
// otherwise. A failure is repeated by running the test again, so they write no file for
// it into the source.
func TestMain(m *testing.M) {
	for name, value := range map[string]string{
		"rapid.checks": "5000", "rapid.seed": "1", "rapid.nofailfile": "true",
	} {
		if err := flag.Set(name, value); err != nil {
			log.Fatal(err)
		}
	}

	os.Exit(m.Run())
}

// TestNoPartHasTwoManagers checks, over drawn files and declarations of them, that no
// part ever has two managers. Whenever Conflicts passes, there is no edit that the
// Check of two generators both allow. Whenever it fails, there is one, so it refuses no
// declarations that could never collide.
func TestNoPartHasTwoManagers(t *testing.T) {
	seen := map[string]int{}

	rapid.Check(t, func(t *rapid.T) { seen[judgeManagers(t)]++ })
	t.Logf("systems by how they were judged: %v", seen)

	for _, how := range []string{conflictsNot, conflictsShared, conflictsFixed} {
		if seen[how] == 0 {
			t.Errorf("no system drawn was judged this way: %s", how)
		}
	}
}

// FuzzManagers checks that no part has two managers, as TestNoPartHasTwoManagers does, on
// files and declarations that go test's fuzzer finds.
func FuzzManagers(f *testing.F) {
	f.Fuzz(rapid.MakeFuzz(func(t *rapid.T) { judgeManagers(t) }))
}

// How a system of generators was judged.
const (
	conflictsNot    = "no conflict, and no edit is open to two"
	conflictsShared = "a conflict, and an edit is open to two"
	conflictsFixed  = "a conflict over a value that an edit may not change where it is"
)

// judgeManagers draws files and generators of them, and fails t unless Conflicts and
// Check agree on whether two may change one thing. It returns how they agreed.
func judgeManagers(t *rapid.T) string {
	base := tree.Files{
		aMarkdown: markdown().Draw(t, aMarkdown), bMarkdown: markdown().Draw(t, bMarkdown),
		ownedYAML: yamlText().Draw(t, ownedYAML), aTOML: tomlText().Draw(t, aTOML),
		plainFile: "1",
	}
	gens := Declarations{}

	for g := range rapid.IntRange(2, 3).Draw(t, "generators") {
		name := fmt.Sprintf("g%d", g)
		gens[name] = model.Files{
			Outputs: rapid.SliceOfN(anyOutput(), 1, 2).Filter(checkable).Draw(t, name),
		}
	}

	conflict := joinedClaims(gens.Conflicts(t.Context(), base))
	shared := openToTwo(t, gens, base)

	switch {
	case conflict == nil && shared == "":
		return conflictsNot
	case conflict == nil:
		t.Fatalf("no conflict, but %s\n%s\n%s", shared, describe(gens), base)
	case shared == "" && !fixes(t, gens, base):
		t.Fatalf("%v, but no edit is open to two\n%s\n%s", conflict, describe(gens), base)
	case shared == "":
		return conflictsFixed
	}

	return conflictsShared
}

// openToTwo returns the first edit of base that the Check of two of gens both allow, or
// nothing for none: another digit in place of one, or a digit more where two may own
// what holds none, at the start of a region, or on a line that opens or closes a value.
func openToTwo(t *rapid.T, gens Declarations, base tree.Files) string {
	for _, file := range slices.Sorted(maps.Keys(base)) {
		contents := base[file]

		for i := range contents {
			before, after := contents[:i], contents[i:]

			var edited string

			switch {
			case after[0] >= '1' && after[0] <= '9':
				edited = before + "0" + after[1:]
			case i > 0 && before[i-1] == '\n' && strings.Contains(lastLine(before), "BEGIN "):
				edited = before + "# 0\n" + after
			case after[0] == '\n' && opensOrCloses(before):
				edited = before + " # 0" + after
			default:
				continue
			}

			to := maps.Clone(base)
			to[file] = edited

			var may []string

			for _, name := range slices.Sorted(maps.Keys(gens)) {
				if gens.Check(t.Context(), name, tree.Diff{From: base, To: to}) == nil {
					may = append(may, name)
				}
			}

			if len(may) > 1 {
				return fmt.Sprintf("%v may each make %s\n%s", may, file, edited)
			}
		}
	}

	return ""
}

// opensOrCloses reports whether the last line of text opens or closes a value, or is a
// TOML table's header.
func opensOrCloses(text string) bool {
	line := text[strings.LastIndex(text, "\n")+1:]

	return strings.HasPrefix(line, "[") || strings.HasSuffix(line, ":") ||
		strings.HasSuffix(line, "{") || strings.HasSuffix(line, " [") ||
		line == "}" || line == "]"
}

// lastLine returns the last line of text, which ends in a newline.
func lastLine(text string) string {
	text = strings.TrimSuffix(text, "\n")

	return text[strings.LastIndex(text, "\n")+1:]
}

// fixes reports whether one of gens owns a value of base that it may not change where it
// is, such as a TOML table it names whole: a value with no range. Two owners of it are
// in conflict, as are its owner and one that writes the file whole, though no edit of it
// is open to both.
func fixes(t *rapid.T, gens Declarations, base tree.Files) bool {
	for _, f := range gens {
		for _, o := range f.Outputs {
			if o.Kind != model.Shared {
				continue
			}

			files, err := base.Matching(t.Context(), o.Paths)
			if err != nil {
				t.Fatal(err)
			}

			for _, file := range files {
				m, err := o.Part.Mask(base[file])
				if err != nil {
					t.Fatal(err)
				}

				if slices.ContainsFunc(m.Values, func(v model.Value) bool {
					return !slices.ContainsFunc(m.Ranges, func(r model.Range) bool { return r.Name == v.Name })
				}) {
					return true
				}
			}
		}
	}

	return false
}

// checkable reports whether outputs, one generator's, claim no file of one kind by
// several parts but marked regions. Conflicts refuses the rest, whatever other generators
// claim, as TestSeveralParts holds.
func checkable(outputs []model.Output) bool {
	parts, regions := map[string]int{}, map[string]int{}

	for _, o := range outputs {
		if o.Kind != model.Shared {
			continue
		}

		kind := path.Ext(o.Paths[0])
		parts[kind]++

		if o.Part.Marked() {
			regions[kind]++
		}
	}

	for kind, n := range parts {
		if n > 1 && regions[kind] < n {
			return false
		}
	}

	return true
}

// anyOutput draws an output: a file or a glob written whole, or a part of the files of one
// kind.
func anyOutput() *rapid.Generator[model.Output] {
	shared := func(paths []string, parts ...model.Part) *rapid.Generator[model.Output] {
		return rapid.Custom(func(t *rapid.T) model.Output {
			return model.Output{
				Kind:  model.Shared,
				Paths: []string{rapid.SampledFrom(paths).Draw(t, "of")},
				Part:  rapid.SampledFrom(parts).Draw(t, "part"),
			}
		})
	}
	lines := []model.Part{
		model.LineCommentRegions("#"), model.LineCommentRegions("#", regionOne),
		model.LineCommentRegions("#", regionTwo),
	}

	return rapid.OneOf(
		rapid.Map(
			rapid.SampledFrom([]string{
				aMarkdown, bMarkdown, ownedYAML, aTOML, plainFile, markdownFiles, everyFile,
			}),
			func(p string) model.Output {
				return model.Output{Kind: model.Exclusive, Paths: []string{p}}
			}),
		shared([]string{aMarkdown, bMarkdown, markdownFiles},
			model.Regions(), model.Regions(regionOne), model.Regions(regionTwo)),
		shared([]string{ownedYAML, yamlFiles}, append(lines,
			model.Field("a"), model.Field("b"), model.Field("a", "a"), model.Field("a", "b"))...),
		shared([]string{aTOML, tomlFiles}, append(lines,
			model.TOMLKeys("a"), model.TOMLKeys("b"), model.TOMLKeys("a.a"), model.TOMLKeys("a.b"),
			model.TOMLKeys("a.*"), model.TOMLKeys("*"), model.TOMLKeys("b", "a.b"))...),
	)
}

// markdown draws a Markdown file: prose, with regions in it.
func markdown() *rapid.Generator[string] {
	return marked("<!-- %s %s -->\n", rapid.SampledFrom([]string{"1\n2\n", "1\n2\n3\n4\n"}))
}

// yamlText draws a YAML file of one document or two, with the fields a and b, each a
// number, a sequence, or a mapping of them in either form, and regions around some lines.
func yamlText() *rapid.Generator[string] {
	document := rapid.SampledFrom([]string{
		"a: 1\nb: 2 # 3\n",
		"a:\n  b: 1\n  a: 2\nb: 3\n",
		"b: 1\na: {a: 2, b: 3}\n",
		"a:\n  b:\n    a: 1\n  a: 2\n",
		"b:\n  a: 1\n",
		"a:\n- 1\n# 2\n- 3\n# 4\nb: 5\n",
		"a: {\n  a: 1\n}\nb: [\n  2\n]\n",
	})

	return marked("# %s %s\n", rapid.Custom(func(t *rapid.T) string {
		text := document.Draw(t, "document")
		if rapid.Bool().Draw(t, "holds two") {
			text += "---\n" + document.Draw(t, "second")
		}

		return text
	}))
}

// tomlText draws a TOML file with the keys a and b, each a number, or a table of them in
// any form, and regions around some lines.
func tomlText() *rapid.Generator[string] {
	return marked("# %s %s\n", rapid.SampledFrom([]string{
		"a = 1\nb = 2\n",
		"b = 1\n[a]\na = 2\nb = 3\n",
		"b = 1\na = {a = 2, b = 3}\n",
		"a.a = 1\na.b = 2\nb = 3\n",
		"b = 1\n[[a]]\na = 2\n[[a]]\nb = 3\n",
		"a = [\n  1,\n  2,\n]\nb = 3 # 4\n",
		"[a]\n[b]\na = 1\n",
	}))
}

// marked draws one of texts with up to two regions in it, marked in the form of
// marker: apart, one inside the other, or empty, and never one across the other's end.
func marked(marker string, texts *rapid.Generator[string]) *rapid.Generator[string] {
	return rapid.Custom(func(t *rapid.T) string {
		out := slices.Collect(strings.Lines(texts.Draw(t, "text")))

		for _, name := range []string{regionOne, regionTwo} {
			if !rapid.Bool().Draw(t, "holds region "+name) {
				continue
			}

			from := rapid.IntRange(0, len(out)).Draw(t, "from")
			to := rapid.IntRange(from, len(out)).Draw(t, "to")

			// A region is whole inside another or outside it.
			for strings.Count(strings.Join(out[from:to], ""), " BEGIN ") !=
				strings.Count(strings.Join(out[from:to], ""), " END ") {
				to--
			}

			out = slices.Concat(out[:from], []string{fmt.Sprintf(marker, "BEGIN", name)},
				out[from:to], []string{fmt.Sprintf(marker, "END", name)}, out[to:])
		}

		return strings.Join(out, "")
	})
}

// describe lists each generator's outputs, for a failure.
func describe(gens Declarations) string {
	var b strings.Builder

	for _, name := range slices.Sorted(maps.Keys(gens)) {
		fmt.Fprintf(&b, "%s:", name)

		for _, o := range gens[name].Outputs {
			if o.Kind == model.Shared {
				fmt.Fprintf(&b, " %v of %v", o.Part, o.Paths)
			} else {
				fmt.Fprintf(&b, " %v whole", o.Paths)
			}
		}

		b.WriteString("\n")
	}

	return b.String()
}
