// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package ownership

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// A ConflictError is two claims on the same of File, a floor's on a value of it
// no output owns, or parts one generator may not claim it by together, as Message says.
type ConflictError struct {
	File, Message string
}

// Error returns c's message.
func (c ConflictError) Error() string { return c.Message }

// Conflicts returns each file of source a generator claims, sorted, and
// each conflict among the claims, where two generators claim the same of a
// file, so that which wrote it last would decide what it holds: when one
// writes the file whole and another claims any of it, or when what two own
// of it meets, as the file stands: the same setter, region, field,
// requirement, replace or TOML key, or one inside another, such as a field
// in a region. A claim on a file, or on a value of one, that is not there
// yet owns nothing, so it conflicts with none until the tree holds it. A
// claim that yields to every other, a normalizer's or a Cleanup, conflicts
// with none. A floor owns nothing, so it conflicts with no owner, but each
// value it floors must have one.
//
// It returns one too for each file a generator claims by several parts, floors
// among them, unless markers set every one of them apart. Check takes out of a
// file what each part claims in turn, and what is left of one that is not
// marked is not always a file the next part can read. So a generator claims a
// file by one part, such as one TOMLKeys that names several keys, or by marked
// regions alone. One it writes whole or normalizes, Check holds in another way.
//
// Check holds each generator to its claims as it runs; Conflicts holds the
// claims to one another before any runs. Its error is why it could not judge
// them.
func (g Declarations) Conflicts(
	ctx context.Context, source tree.Tree,
) (claimed []string, found []ConflictError, err error) {
	byFile := map[string][]claim{}

	for _, name := range slices.Sorted(maps.Keys(g)) {
		owning, ownedErr := owned(ctx, g[name], source)
		if ownedErr != nil {
			return nil, nil, fmt.Errorf("%s: %w", name, ownedErr)
		}

		for _, o := range owning {
			for _, file := range o.files {
				byFile[file] = append(byFile[file], claim{name, o.Output})
			}
		}

		several, severalErr := severalParts(ctx, name, g[name], source)
		if severalErr != nil {
			return nil, nil, fmt.Errorf("%s: %w", name, severalErr)
		}

		found = append(found, several...)
	}

	among, err := conflicts(byFile, func(file string) (string, error) {
		return source.Contents(ctx, file)
	})
	if err != nil {
		return nil, nil, err
	}

	return slices.Sorted(maps.Keys(byFile)), append(found, among...), nil
}

// severalParts returns a conflict for each file of source that generator, which declares
// f, would be held to by several parts taken out of it in turn, as checkChange does, of
// which one is not marked. A file it writes whole, or normalizes, is held otherwise.
func severalParts(
	ctx context.Context, generator string, f model.Files, source tree.Tree,
) ([]ConflictError, error) {
	// Most generators have one part at most, and need no file looked for.
	if !readsFormat(f.Outputs) || len(f.Outputs) == 1 {
		return nil, nil
	}

	outputs, err := Resolve(ctx, f.Outputs, source)
	if err != nil {
		return nil, err
	}

	byFile := map[string][]model.Output{}

	for _, o := range outputs {
		if len(o.Paths) == 0 {
			continue
		}

		files, matchErr := source.Matching(ctx, o.Paths)
		if matchErr != nil {
			return nil, matchErr
		}

		for _, file := range files {
			byFile[file] = append(byFile[file], o)
		}
	}

	var found []ConflictError

	for _, file := range slices.Sorted(maps.Keys(byFile)) {
		parts := inTurn(byFile[file])
		if len(parts) < 2 || !readsFormat(parts) {
			continue
		}

		named := make([]string, 0, len(parts))
		for _, o := range parts {
			named = append(named, o.Part.String())
		}

		found = append(found, ConflictError{file, fmt.Sprintf(
			"%s claims %s by several parts, %s: declare one part of it, such as one "+
				"TOMLKeys that names several keys, or marked regions alone",
			generator, file, strings.Join(named, " and "))})
	}

	return found, nil
}

// inTurn returns those of outputs, one generator's that name a file, whose parts
// checkChange takes out of the file in turn: none, when one of them writes the file whole
// or normalizes it.
func inTurn(outputs []model.Output) []model.Output {
	var parts []model.Output

	for _, o := range outputs {
		switch {
		case o.Kind == model.Exclusive || o.Part.Normalizes():
			return nil
		case !o.Part.Lifecycle():
			parts = append(parts, o)
		}
	}

	return parts
}

// readsFormat reports whether one of outputs claims a part of a file that no markers set
// apart, which is found by reading the file in its format.
func readsFormat(outputs []model.Output) bool {
	for i := range outputs {
		p := outputs[i].Part
		if outputs[i].Kind == model.Shared && !p.Normalizes() && !p.Lifecycle() && !p.Marked() {
			return true
		}
	}

	return false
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
	ctx context.Context, f model.Files, source tree.Tree, among func(file string) bool,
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

			if o.Kind == model.Exclusive {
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
	model.Output

	files []string
}

// owned returns f's outputs that do not yield, each with the files of source
// it names.
func owned(ctx context.Context, f model.Files, source tree.Tree) ([]output, error) {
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
	output    model.Output
}

// yields reports whether o claims nothing another output may claim: a
// normalizer's claim, a Seed or a Cleanup.
func yields(o *model.Output) bool {
	return o.Kind == model.Shared && (o.Part.Normalizes() || o.Part.Lifecycle())
}

// conflicts returns the conflicts among the claims on each file of byFile,
// none of which yields; read returns a file's contents. A Shared claim claims
// of a file only what it owns of it as the file stands: a setter's claim on a
// file with no such setter claims nothing.
func conflicts(
	byFile map[string][]claim, read func(string) (string, error),
) ([]ConflictError, error) {
	var found []ConflictError

	for _, file := range slices.Sorted(maps.Keys(byFile)) {
		claims := byFile[file]

		another := func(c claim) bool { return c.generator != claims[0].generator }
		floor := func(c claim) bool { return c.output.Floor }

		if !slices.ContainsFunc(claims, another) && !slices.ContainsFunc(claims, floor) {
			continue
		}

		contents, err := read(file)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", file, err)
		}

		owning, err := claimed(file, contents, claims)
		if err != nil {
			return nil, err
		}

		found = append(found, wholeConflicts(file, owning)...)
		found = append(found, partConflicts(file, contents, owning)...)
	}

	return found, nil
}

// owning is a claim on a file with what it owns of it, and where, for a Shared claim.
type owning struct {
	claim

	values []model.Value
	ranges []model.Range
}

// claimed returns the claims on file, as contents holds it, that claim any of
// it: every Exclusive one, and each Shared one that owns something of it.
func claimed(file, contents string, claims []claim) ([]owning, error) {
	var out []owning

	for _, c := range claims {
		if c.output.Kind == model.Exclusive {
			out = append(out, owning{claim: c})

			continue
		}

		m, err := c.output.Part.Mask(contents)
		if err != nil {
			return nil, fmt.Errorf("%s, as %s claims it: %w", file, c.generator, err)
		}

		if len(m.Values) > 0 || len(m.Ranges) > 0 {
			out = append(out, owning{c, m.Values, m.Ranges})
		}
	}

	return out, nil
}

// wholeConflicts returns a conflict for each pair of claims on file, of
// different generators, of which one writes it whole.
func wholeConflicts(file string, claims []owning) []ConflictError {
	var found []ConflictError

	seen := map[string]bool{}

	for i := range claims {
		for j := i + 1; j < len(claims); j++ {
			a, b := &claims[i], &claims[j]
			if a.generator == b.generator {
				continue
			}

			if b.output.Kind == model.Exclusive && a.output.Kind != model.Exclusive {
				a, b = b, a
			}

			var msg string

			switch {
			case b.output.Kind == model.Exclusive:
				msg = fmt.Sprintf("%s and %s both write %s whole", a.generator, b.generator, file)
			case a.output.Kind == model.Exclusive:
				msg = fmt.Sprintf("%s writes %s whole, and %s claims %s of it",
					a.generator, file, b.generator, b.output.Part)
			}

			if msg != "" && !seen[msg] {
				seen[msg] = true
				found = append(found, ConflictError{file, msg})
			}
		}
	}

	return found
}

// partConflicts returns a conflict for each two things of file, which holds contents,
// that the Shared claims of two generators own and that meet, and for each a floor
// raises that none owns.
func partConflicts(file, contents string, claims []owning) []ConflictError {
	var found []ConflictError

	owned := map[string]bool{}

	for i := range claims {
		a := &claims[i]
		if a.output.Floor {
			continue
		}

		for _, v := range a.values {
			owned[a.named(v.Name)] = true
		}

		for j := i + 1; j < len(claims); j++ {
			b := &claims[j]
			if !b.output.Floor && a.generator != b.generator {
				found = append(found, meetings(file, contents, a, b)...)
			}
		}
	}

	for i := range claims {
		c := &claims[i]
		if !c.output.Floor {
			continue
		}

		for _, v := range c.values {
			if id := c.named(v.Name); !owned[id] {
				found = append(found, ConflictError{file, fmt.Sprintf(
					"%s floors the %s of %s, which no output owns", c.generator, id, file)})
			}
		}
	}

	return found
}

// named names the value name of what o owns, by its kind.
func (o *owning) named(name string) string {
	return o.output.Part.Owns() + " " + name
}

// ranged reports whether o has a range for the value name.
func (o *owning) ranged(name string) bool {
	return slices.ContainsFunc(o.ranges, func(r model.Range) bool { return r.Name == name })
}

// meetings returns a conflict for each value of file, which holds contents, that a
// owns and that meets one b owns, at the first line where they do. Two values with
// ranges meet where those do; one with none meets another of the same name.
func meetings(file, contents string, a, b *owning) []ConflictError {
	var found []ConflictError

	seen := map[[2]string]bool{}

	for _, r := range a.ranges {
		for _, s := range b.ranges {
			names := [2]string{r.Name, s.Name}
			if !r.Meets(s) || seen[names] {
				continue
			}

			seen[names] = true

			found = append(found, ConflictError{file, meeting(file, contents, a, b, r, s)})
		}
	}

	for _, v := range a.values {
		same := slices.ContainsFunc(b.values, func(w model.Value) bool {
			return a.named(v.Name) == b.named(w.Name)
		})
		if !same || a.ranged(v.Name) && b.ranged(v.Name) {
			continue
		}

		found = append(found, ConflictError{file, fmt.Sprintf("%s and %s both own the %s of %s",
			a.generator, b.generator, a.named(v.Name), file)})
	}

	return found
}

// meeting says that r, of what a owns of file, which holds contents, and s, of what b
// owns of it, meet: that they are one value, or how one lies on the other, and the line
// of file where they do.
func meeting(file, contents string, a, b *owning, r, s model.Range) string {
	at := fmt.Sprintf("line %d", 1+strings.Count(contents[:max(r.From, s.From)], "\n"))

	if a.named(r.Name) == b.named(s.Name) {
		return fmt.Sprintf("%s and %s both own the %s of %s, at %s",
			a.generator, b.generator, a.named(r.Name), file, at)
	}

	same := r.From == s.From && r.To == s.To
	// The outer of the two comes first.
	if !same && r.From >= s.From && r.To <= s.To {
		a, b, r, s = b, a, s, r
	}

	where := "which overlaps it"

	switch {
	case same:
		where = "which holds the same text"
	case s.From >= r.From && s.To <= r.To:
		where = "which is inside it"
	}

	return fmt.Sprintf("%s owns the %s of %s, and %s the %s, %s, at %s",
		a.generator, a.named(r.Name), file, b.generator, b.named(s.Name), where, at)
}
