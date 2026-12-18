// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package ownership

import (
	"fmt"
	"maps"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/tree"
)

// The files, regions and new text the property tests use.
const (
	aMarkdown     = "a.md"
	bMarkdown     = "b.md"
	plainFile     = "c.txt"
	markdownFiles = "*.md"
	everyFile     = "**"
	regionOne     = "one"
	regionTwo     = "two"
	nine          = "\n9\n"
	words         = "Words."
)

// region returns the region name with body, as the docs generator marks one.
func region(name, body string) string {
	return "<!-- BEGIN " + name + " -->\n" + body + "\n<!-- END " + name + " -->\n"
}

// propertyBase is the tree every system claims parts of: prose and regions in
// two Markdown files, and a plain file.
var propertyBase = tree.Files{
	aMarkdown: "# a\n\nProse.\n\n" + region(regionOne, "1") + "\n" + region(regionTwo, "2"),
	bMarkdown: "# b\n\nText.\n\n" + region(regionOne, "1"),
	plainFile: "plain\n",
}

// edit is a change of one part of one file of propertyBase.
type edit struct {
	part string
	to   tree.Files
}

// edits returns a change of each part of each file: its prose, each region,
// and the plain file whole.
func edits() []edit {
	with := func(file, from, to string) tree.Files {
		f := maps.Clone(propertyBase)
		f[file] = strings.Replace(f[file], from, to, 1)

		return f
	}

	return []edit{
		{"a.md prose", with(aMarkdown, "Prose.", words)},
		{"a.md region one", with(aMarkdown, "\n1\n", nine)},
		{"a.md region two", with(aMarkdown, "\n2\n", nine)},
		{"b.md prose", with(bMarkdown, "Text.", words)},
		{"b.md region one", with(bMarkdown, "\n1\n", nine)},
		{"c.txt whole", with(plainFile, "plain", "plane")},
	}
}

// outputs are every output a generator of a system may declare: a file or a
// glob written whole, or every region, or one, of a file or a glob.
func outputs() []declaration.Output {
	whole := []string{aMarkdown, bMarkdown, plainFile, markdownFiles, everyFile}
	regioned := []string{aMarkdown, bMarkdown, markdownFiles}
	parts := []declaration.Part{
		declaration.Regions(), declaration.Regions(regionOne), declaration.Regions(regionTwo),
	}
	out := make([]declaration.Output, 0, len(whole)+len(regioned)*len(parts))

	for _, p := range whole {
		out = append(out, declaration.Output{Kind: declaration.Exclusive, Paths: []string{p}})
	}

	for _, p := range regioned {
		for _, part := range parts {
			out = append(out, declaration.Output{Kind: declaration.Shared, Paths: []string{p}, Part: part})
		}
	}

	return out
}

// No part ever has two managers: whenever Conflicts passes, no edit of one part
// is one two generators' Check both allow; and whenever it fails, one is, so
// it refuses no declarations that could never collide.
func TestNoPartHasTwoManagers(t *testing.T) {
	t.Parallel()

	r := rand.New(rand.NewPCG(3, 4)) //nolint:gosec // a fixed seed repeats the systems on every run.
	pool, all := outputs(), edits()
	ctx := t.Context()

	var passed, refused int

	for range 3000 {
		gens := Declarations{}

		for g := range 2 + r.IntN(2) {
			n := 1 + r.IntN(2)

			writes := make([]declaration.Output, 0, n)
			for range n {
				writes = append(writes, pool[r.IntN(len(pool))])
			}

			gens[fmt.Sprintf("g%d", g)] = declaration.Files{Outputs: writes}
		}

		conflict := gens.Conflicts(ctx, propertyBase)

		var shared []string

		for _, e := range all {
			var allowed []string

			for _, name := range sortedKeys(gens) {
				if gens.Check(ctx, name, tree.Diff{From: propertyBase, To: e.to}) == nil {
					allowed = append(allowed, name)
				}
			}

			if len(allowed) > 1 {
				shared = append(shared, fmt.Sprintf("%s by %v", e.part, allowed))
			}
		}

		switch {
		case conflict == nil && len(shared) > 0:
			t.Fatalf("%s: Conflicts() = nil, but two generators may change %v", describe(gens), shared)
		case conflict != nil && len(shared) == 0:
			t.Fatalf("%s: Conflicts() = %v, but no part may be changed by two", describe(gens), conflict)
		case conflict == nil:
			passed++
		default:
			refused++
		}
	}

	t.Logf("%d systems passed, %d refused", passed, refused)
}

// describe lists each generator's outputs, for a failure.
func describe(gens Declarations) string {
	var b strings.Builder

	for _, name := range sortedKeys(gens) {
		fmt.Fprintf(&b, "%s:", name)

		for _, o := range gens[name].Outputs {
			kind := "Exclusive"
			if o.Kind == declaration.Shared {
				kind = "Shared"
			}

			fmt.Fprintf(&b, " %s%v%v", kind, o.Paths, o.Part)
		}

		b.WriteString("; ")
	}

	return b.String()
}
