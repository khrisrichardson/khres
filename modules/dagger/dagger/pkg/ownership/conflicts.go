// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package ownership

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/tree"
)

// Conflicts fails when two generators claim the same of a file of source, so
// that which wrote it last would decide what it holds: when one writes the
// file whole and another claims any of it, or when two own the same setter,
// region, field, requirement, replace or TOML key of it, as the file stands. A
// claim that yields to every other, a normalizer's or a Cleanup, conflicts with
// none. A floor owns nothing, so it conflicts with no owner, but each value it
// floors must have one. Check holds each generator to its claims as it runs;
// Conflicts holds the claims to one another before any runs.
func (g Declarations) Conflicts(ctx context.Context, source tree.Tree) error {
	byFile := map[string][]claim{}

	for _, name := range sortedKeys(g) {
		owning, err := owned(ctx, g[name], source)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}

		for _, o := range owning {
			for _, file := range o.files {
				byFile[file] = append(byFile[file], claim{name, o.Output})
			}
		}
	}

	return conflicts(byFile, func(file string) (string, error) {
		return source.Contents(ctx, file)
	})
}

// Write is a file a generator writes: whole, or a part of it.
type Write struct {
	File  string
	Whole bool
}

// Written returns the files of source among which f writes, but for what
// yields to every other claim: each file an Exclusive output names, whole, and
// each a Shared one owns something of, as the file stands, a part of it. A
// setter's claim on a file with no such setter writes nothing of it.
func Written(
	ctx context.Context, f declaration.Files, source tree.Tree, among func(file string) bool,
) ([]Write, error) {
	owning, err := owned(ctx, f, source)
	if err != nil {
		return nil, err
	}

	var out []Write

	for _, o := range owning {
		for _, file := range o.files {
			if !among(file) {
				continue
			}

			if o.Kind == declaration.Exclusive {
				out = append(out, Write{file, true})

				continue
			}

			contents, err := source.Contents(ctx, file)
			if err != nil {
				return nil, fmt.Errorf("read %s: %w", file, err)
			}

			m, err := o.Part.Mask(contents)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", file, err)
			}

			if len(m.Values) > 0 {
				out = append(out, Write{file, false})
			}
		}
	}

	return out, nil
}

// output is an output with the files of a directory it names.
type output struct {
	declaration.Output

	files []string
}

// owned returns f's outputs that do not yield, each with the files of source
// it names.
func owned(ctx context.Context, f declaration.Files, source tree.Tree) ([]output, error) {
	writes, err := Resolve(ctx, f.Outputs, source)
	if err != nil {
		return nil, err
	}

	var out []output

	for _, o := range writes {
		if len(o.Paths) == 0 || yields(&o) {
			continue
		}

		files, err := source.Matching(ctx, o.Paths)
		if err != nil {
			return nil, err
		}

		out = append(out, output{o, files})
	}

	return out, nil
}

// claim is an output of a generator that names a file.
type claim struct {
	generator string
	output    declaration.Output
}

// yields reports whether o claims nothing another output may claim: a
// normalizer's claim, a Seed or a Cleanup.
func yields(o *declaration.Output) bool {
	return o.Kind == declaration.Shared && (o.Part.Normalizes() || o.Part.Lifecycle())
}

// conflicts returns the conflicts among the claims on each file of byFile,
// none of which yields; read returns a file's contents. A Shared claim claims
// of a file only what it owns of it as the file stands: a setter's claim on a
// file with no such setter claims nothing.
func conflicts(byFile map[string][]claim, read func(string) (string, error)) error {
	var errs []error

	for _, file := range sortedKeys(byFile) {
		claims := byFile[file]

		another := func(c claim) bool { return c.generator != claims[0].generator }
		floor := func(c claim) bool { return c.output.Floor }

		if !slices.ContainsFunc(claims, another) && !slices.ContainsFunc(claims, floor) {
			continue
		}

		contents, err := read(file)
		if err != nil {
			return fmt.Errorf("read %s: %w", file, err)
		}

		owning, err := claimed(file, contents, claims)
		if err != nil {
			return err
		}

		errs = append(errs, wholeConflicts(file, owning)...)
		errs = append(errs, partConflicts(file, owning)...)
	}

	return errors.Join(errs...)
}

// owning is a claim on a file with what it owns of it, for a Shared claim.
type owning struct {
	claim

	values []declaration.Value
}

// claimed returns the claims on file, as contents holds it, that claim any of
// it: every Exclusive one, and each Shared one that owns something of it.
func claimed(file, contents string, claims []claim) ([]owning, error) {
	var out []owning

	for _, c := range claims {
		if c.output.Kind == declaration.Exclusive {
			out = append(out, owning{claim: c})

			continue
		}

		m, err := c.output.Part.Mask(contents)
		if err != nil {
			return nil, fmt.Errorf("%s, as %s claims it: %w", file, c.generator, err)
		}

		if len(m.Values) > 0 {
			out = append(out, owning{c, m.Values})
		}
	}

	return out, nil
}

// wholeConflicts returns a conflict for each pair of claims on file, of
// different generators, of which one writes it whole.
func wholeConflicts(file string, claims []owning) []error {
	var errs []error

	seen := map[string]bool{}

	for i := range claims {
		for j := i + 1; j < len(claims); j++ {
			a, b := &claims[i], &claims[j]
			if a.generator == b.generator {
				continue
			}

			if b.output.Kind == declaration.Exclusive && a.output.Kind != declaration.Exclusive {
				a, b = b, a
			}

			var msg string

			switch {
			case b.output.Kind == declaration.Exclusive:
				msg = fmt.Sprintf("%s and %s both write %s whole", a.generator, b.generator, file)
			case a.output.Kind == declaration.Exclusive:
				msg = fmt.Sprintf("%s writes %s whole, and %s claims %s of it",
					a.generator, file, b.generator, b.output.Part)
			}

			if msg != "" && !seen[msg] {
				seen[msg] = true
				errs = append(errs, errors.New(msg))
			}
		}
	}

	return errs
}

// partConflicts returns a conflict for each thing of file that the Shared
// claims of two generators own, and for each a floor raises that none owns.
func partConflicts(file string, claims []owning) []error {
	var errs []error

	owners := map[string]string{}

	for i := range claims {
		c := &claims[i]
		if c.output.Floor {
			continue
		}

		for _, v := range c.values {
			id := c.output.Part.Owns() + " " + v.Name

			owner, ok := owners[id]
			switch {
			case !ok:
				owners[id] = c.generator
			case owner != c.generator:
				errs = append(errs, fmt.Errorf("%s and %s both own the %s of %s",
					owner, c.generator, id, file))
			}
		}
	}

	for i := range claims {
		c := &claims[i]
		if !c.output.Floor {
			continue
		}

		for _, v := range c.values {
			id := c.output.Part.Owns() + " " + v.Name
			if _, ok := owners[id]; !ok {
				errs = append(errs, fmt.Errorf("%s floors the %s of %s, which no output owns",
					c.generator, id, file))
			}
		}
	}

	return errs
}
