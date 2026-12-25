// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package attributes marks in a workspace's .gitattributes each file a generator
// writes whole, for the module's Attributes generator, from any tree.
package attributes

import (
	"context"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	gitattributes "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/attributes"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// Region is the region of the root .gitattributes that Edits writes.
const Region = "generated"

// CommentPrefix starts a comment line of a .gitattributes, as of a
// .gitignore.
const CommentPrefix = "#"

// generatedAttributes are the attributes of each file a generator writes whole:
// GitHub collapses it in reviews, the git/attributes package keeps it from
// formatters and linters, and a rebase keeps its upstream copy, which
// regenerating writes again.
const generatedAttributes = "linguist-generated=true merge=generated"

// Edits returns the edit that writes the root .gitattributes of source, with its
// region marking the files the Exclusive outputs of generators name. It fails
// when the .gitattributes holds no region, or an entry outside it marks
// generated a file no output of generators names.
func Edits(
	ctx context.Context, source tree.Tree, generators ownership.Declarations,
) (tree.Edits, error) {
	contents, err := source.Contents(ctx, declaration.Attributes)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", declaration.Attributes, err)
	}

	masked, err := declaration.LineCommentRegions(CommentPrefix, Region).Mask(contents)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", declaration.Attributes, err)
	}

	placeholder := declaration.Owned + " " + Region + "\n"
	if len(masked.Values) != 1 {
		return nil, fmt.Errorf("%s holds %d regions %s, want one: mark it with "+
			"%[4]s BEGIN %[3]s and %[4]s END %[3]s lines", declaration.Attributes,
			len(masked.Values), Region, CommentPrefix)
	}

	err = declaredByHand(ctx, source, generators, strings.Replace(masked.Text, placeholder, "", 1))
	if err != nil {
		return nil, err
	}

	region, err := generatedRegion(ctx, source, generators)
	if err != nil {
		return nil, err
	}

	return tree.Edits{tree.Write(declaration.Attributes, strings.Replace(masked.Text, placeholder,
		CommentPrefix+" BEGIN "+Region+"\n"+region+
			CommentPrefix+" END "+Region+"\n", 1))}, nil
}

// generatedRegion returns the entries of the files each Exclusive output of
// generators names in source, each generator's under a comment naming it, in
// the order of their names.
func generatedRegion(
	ctx context.Context, source tree.Tree, generators ownership.Declarations,
) (string, error) {
	var groups []string

	for _, name := range slices.Sorted(maps.Keys(generators)) {
		var exclusive []declaration.Output

		for i, o := range generators[name].Outputs {
			if o.Kind == declaration.Exclusive && !marksItself(&generators[name].Outputs[i]) {
				exclusive = append(exclusive, o)
			}
		}

		resolved, err := ownership.Resolve(ctx, exclusive, source)
		if err != nil {
			return "", fmt.Errorf("%s: %w", name, err)
		}

		var b strings.Builder

		for _, o := range resolved {
			for _, p := range o.Paths {
				b.WriteString(gitattributes.Pattern(p) + " " + generatedAttributes + "\n")
			}
		}

		if b.Len() > 0 {
			groups = append(groups, CommentPrefix+" "+name+"\n"+b.String())
		}
	}

	return strings.Join(groups, "\n"), nil
}

// marksItself reports whether o writes a .gitattributes among its files, which
// marks them where they are.
func marksItself(o *declaration.Output) bool {
	return slices.ContainsFunc(o.Paths, func(p string) bool {
		return path.Base(p) == declaration.Attributes
	})
}

// declaredByHand fails unless every file each entry of attrs, the entries
// kept by hand, marks generated is one an output of generators that writes it
// whole names in source, and every entry marks one.
func declaredByHand(
	ctx context.Context, source tree.Tree, generators ownership.Declarations, attrs string,
) error {
	marking := gitattributes.Marking(attrs)
	if len(marking) == 0 {
		return nil
	}

	var written []string

	for _, name := range slices.Sorted(maps.Keys(generators)) {
		resolved, err := ownership.Resolve(ctx, generators[name].Outputs, source)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}

		for i := range resolved {
			if writesWhole(&resolved[i]) {
				written = append(written, resolved[i].Paths...)
			}
		}
	}
	// An empty Include would keep every file.
	var declared []string

	if len(written) > 0 {
		var err error

		if declared, err = source.Matching(ctx, written); err != nil {
			return err
		}
	}

	files, err := source.Matching(ctx, []string{"**"})
	if err != nil {
		return err
	}

	var undeclared []string

	for i := range marking {
		marked := slices.DeleteFunc(slices.Clone(files), func(f string) bool {
			return !marking[i].Matches(f)
		})

		if len(marked) == 0 || slices.ContainsFunc(marked, func(f string) bool {
			_, ok := slices.BinarySearch(declared, f)

			return !ok
		}) {
			undeclared = append(undeclared, marking[i].Pattern)
		}
	}

	if len(undeclared) > 0 {
		return fmt.Errorf("%s marks generated what no generator declares it writes, "+
			"%s: declare each in the generator that writes it, or remove its entry",
			declaration.Attributes, strings.Join(undeclared, ", "))
	}

	return nil
}

// writesWhole reports whether o writes all that the files it names hold, as
// linguist-generated means: alone, or with a normalizer's part, which owns all
// of a file that no other output owns, such as go mod tidy's checksums. A
// part that owns only some values, such as the keys of a TOML file or regions
// between markers, leaves the rest to a hand. A formatter's Layout, which every
// file may carry, writes no content, nor does an output that only creates or
// removes a file, or a floor, which only raises what another owns.
func writesWhole(o *declaration.Output) bool {
	if o.Kind == declaration.Exclusive {
		return true
	}

	return !o.Floor && !o.Part.Lifecycle() && o.Part.Normalizes() &&
		o.Part.String() != declaration.Layout().String()
}
