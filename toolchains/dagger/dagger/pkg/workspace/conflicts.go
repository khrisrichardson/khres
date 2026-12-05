// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"dagger.io/dagger/core"
)

// Conflicts fails when two generators claim the same of a file of source, so
// that which wrote it last would decide what it holds: when one writes the
// file whole and another claims any of it, or when two own the same setter,
// region, field, requirement, replace or TOML key of it, as the file stands. A
// claim that yields to every other, a normalizer's or a Cleanup, conflicts with
// none. Check holds each generator to its claims as it runs; Conflicts holds
// the claims to one another before any runs.
func (g Generators) Conflicts(ctx context.Context, source *core.Directory) error {
	byFile := map[string][]claim{}
	for _, name := range sortedKeys(g) {
		owning, err := g[name].owning(ctx, source)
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
		return source.File(file).Contents(ctx)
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
func (f Files) Written(
	ctx context.Context, source *core.Directory, among func(file string) bool,
) ([]Write, error) {
	owning, err := f.owning(ctx, source)
	if err != nil {
		return nil, err
	}
	var out []Write
	for _, o := range owning {
		for _, file := range o.files {
			if !among(file) {
				continue
			}
			if o.Kind == Exclusive {
				out = append(out, Write{file, true})
				continue
			}
			contents, err := source.File(file).Contents(ctx)
			if err != nil {
				return nil, fmt.Errorf("read %s: %w", file, err)
			}
			m, err := o.Part.mask(contents)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", file, err)
			}
			if len(m.values) > 0 {
				out = append(out, Write{file, false})
			}
		}
	}
	return out, nil
}

// output is an output with the files of a directory it names.
type output struct {
	Output
	files []string
}

// owning returns f's outputs that do not yield, each with the files of source
// it names.
func (f Files) owning(ctx context.Context, source *core.Directory) ([]output, error) {
	writes, err := resolve(ctx, f.Writes, source)
	if err != nil {
		return nil, err
	}
	var out []output
	for _, o := range writes {
		if len(o.Paths) == 0 || o.yields() {
			continue
		}
		files, err := Matching(ctx, source, o.Paths)
		if err != nil {
			return nil, err
		}
		out = append(out, output{o, files})
	}
	return out, nil
}

// Matching returns the files of source that patterns match, which the engine
// matches.
func Matching(ctx context.Context, source *core.Directory, patterns []string) ([]string, error) {
	entries, err := source.Filter(core.DirectoryFilterOpts{Include: patterns}).Glob(ctx, "**")
	if err != nil {
		return nil, fmt.Errorf("find %v: %w", patterns, err)
	}
	return slices.DeleteFunc(entries, func(e string) bool { return strings.HasSuffix(e, "/") }), nil
}

// claim is an output of a generator that names a file.
type claim struct {
	generator string
	output    Output
}

// yields reports whether o claims nothing another output may claim: a
// normalizer's claim, a Seed or a Cleanup.
func (o *Output) yields() bool {
	return o.Kind == Shared && (o.Part.normalizes() || o.Part.lifecycle())
}

// owns names what a part owns of a file, for a conflict: setters of either
// kind, which may name the same setter, are one.
func (p Part) owns() string {
	switch p.kind {
	case sourceSetters, fileSetters:
		return "setter"
	case regions:
		return "region"
	case field:
		return "field"
	case goRequires:
		return "requirement"
	case goReplaces:
		return "replace"
	case tomlKeys:
		return "TOML key"
	case workspaceReplaces:
		return "workspace replace"
	case layout, tidy, cleanup, seed:
	}
	return p.String()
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
		if !slices.ContainsFunc(claims, another) {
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
	values []value
}

// claimed returns the claims on file, as contents holds it, that claim any of
// it: every Exclusive one, and each Shared one that owns something of it.
func claimed(file, contents string, claims []claim) ([]owning, error) {
	var out []owning
	for _, c := range claims {
		if c.output.Kind == Exclusive {
			out = append(out, owning{claim: c})
			continue
		}
		m, err := c.output.Part.mask(contents)
		if err != nil {
			return nil, fmt.Errorf("%s, as %s claims it: %w", file, c.generator, err)
		}
		if len(m.values) > 0 {
			out = append(out, owning{c, m.values})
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
			if b.output.Kind == Exclusive && a.output.Kind != Exclusive {
				a, b = b, a
			}
			var msg string
			switch {
			case b.output.Kind == Exclusive:
				msg = fmt.Sprintf("%s and %s both write %s whole", a.generator, b.generator, file)
			case a.output.Kind == Exclusive:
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
// claims of two generators own.
func partConflicts(file string, claims []owning) []error {
	var errs []error
	owners := map[string]string{}
	for i := range claims {
		c := &claims[i]
		for _, v := range c.values {
			id := c.output.Part.owns() + " " + v.name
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
	return errs
}
