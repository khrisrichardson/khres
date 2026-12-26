// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package ownership holds the generators of a workspace to what each declares
// it writes: what a generator changes beyond its declared outputs, and which
// files, or parts of files, two generators both own: a conflict.
//
// It rests on declaration and tree, and imports no Dagger: tree/directory adapts
// Dagger's Changeset for a caller that has one.
package ownership

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// Declarations are what the generators of a workspace declare, each by its
// manager's name, <module>/<function>.
type Declarations map[string]model.Files

// scope is how much of the workspace's declarations a check sees.
type scope int

const (
	// every is a check that sees every generator's declaration, as the
	// reconcile's does.
	every scope = iota
	// own is a check that sees only the generator's own declaration, as a
	// generator's check of itself does.
	own
)

// Check fails unless every change of cs is one generator may make: to a file an
// output of its own names, and, for a file it shares, to what it owns of it. It
// takes g to hold every generator's declaration, so a floor may raise only a
// value another output of g owns.
//
// It fails too, whatever cs changes, for a generator that claims a file by
// several parts, as Conflicts says.
func (g Declarations) Check(ctx context.Context, generator string, cs tree.Changes) error {
	return g.checkIn(ctx, generator, cs, every)
}

// CheckOwn checks cs as Check does, from generator's own declaration alone, as
// a generator checks its own change before it returns it. It holds a floor to
// raising values, in their order, and to adding and dropping none, but not to
// raising only a value another output owns, which no other declaration here
// shows: the reconcile's Check, which every declaration reaches, holds a floor
// to that.
func (g Declarations) CheckOwn(ctx context.Context, generator string, cs tree.Changes) error {
	return g.checkIn(ctx, generator, cs, own)
}

// checkIn is Check and CheckOwn, in a check that sees what s says.
func (g Declarations) checkIn(
	ctx context.Context, generator string, cs tree.Changes, s scope,
) error {
	f, ok := g[generator]
	if !ok {
		return fmt.Errorf("%s declares no Files", generator)
	}

	for _, source := range []tree.Tree{cs.Before(), cs.After()} {
		several, err := severalParts(ctx, generator, f, source)
		if err != nil {
			return err
		}

		if len(several) > 0 {
			return several[0]
		}
	}

	writes, err := Resolve(ctx, f.Outputs, cs.Before(), cs.After())
	if err != nil {
		return err
	}

	var all []string
	for _, o := range writes {
		all = append(all, o.Paths...)
	}

	undeclared, err := cs.Changed(ctx, nil, all)
	if err != nil {
		return err
	}

	if len(undeclared) > 0 {
		var every []string
		if every, err = cs.Changed(ctx, nil, nil); err != nil {
			return err
		}

		undeclared = beyondDeclared(undeclared, every)
	}

	if len(undeclared) > 0 {
		return fmt.Errorf("%s changes what it does not declare: %s",
			generator, strings.Join(undeclared, ", "))
	}

	byFile, err := covered(ctx, cs, writes)
	if err != nil {
		return err
	}

	for _, file := range sortedKeys(byFile) {
		if err := g.checkFile(ctx, generator, cs, file, byFile[file], s); err != nil {
			return err
		}
	}

	return nil
}

// checkFile checks the change cs makes to file, which outputs of generator
// name, in a check that sees what s says.
func (g Declarations) checkFile(
	ctx context.Context, generator string, cs tree.Changes, file string, outputs []model.Output,
	s scope,
) error {
	exclusive := func(o model.Output) bool { return o.Kind == model.Exclusive }
	if slices.ContainsFunc(outputs, exclusive) {
		return nil
	}

	if !slices.ContainsFunc(outputs, func(o model.Output) bool { return !o.Part.Lifecycle() }) {
		was, err := cs.Before().Exists(ctx, file)
		if err != nil {
			return fmt.Errorf("read %s before: %w", file, err)
		}

		is, err := cs.After().Exists(ctx, file)
		if err != nil {
			return fmt.Errorf("read %s after: %w", file, err)
		}

		return comesOrGoes(generator, file, outputs, was, is)
	}

	before, after, err := contents(ctx, cs, file)
	if err != nil {
		return err
	}

	others := map[string][]model.Output{}

	if slices.ContainsFunc(outputs, func(o model.Output) bool {
		return o.Part.Normalizes() || o.Floor
	}) {
		for _, name := range sortedKeys(g) {
			if name == generator {
				continue
			}

			writes, err := Resolve(ctx, g[name].Outputs, cs.Before(), cs.After())
			if err != nil {
				return err
			}

			byFile, err := covered(ctx, cs, writes)
			if err != nil {
				return err
			}

			if len(byFile[file]) > 0 {
				others[name] = byFile[file]
			}
		}
	}

	return checkChange(generator, file, outputs, others, before, after, s)
}

// beyondDeclared returns the paths of undeclared, the changes no output names,
// that are not a directory holding a change an output names: the engine lists
// a directory added or removed with its files, and such a directory is the
// declared file's, as a path. every is all the changes, directories with a
// trailing slash.
func beyondDeclared(undeclared, every []string) []string {
	out := []string{}

	for _, p := range undeclared {
		dir, isDir := strings.CutSuffix(p, "/")
		if isDir && slices.ContainsFunc(every, func(q string) bool {
			return strings.HasPrefix(q, dir+"/") && !strings.HasSuffix(q, "/") &&
				!slices.Contains(undeclared, q)
		}) {
			continue
		}

		out = append(out, p)
	}

	return out
}

// comesOrGoes fails unless generator, whose only claims on file, its outputs,
// are Seed or Cleanup, made a change one of them allows: a Seed writing the
// file where there was none, or a Cleanup removing it. was and is are whether
// the file is there before and after.
func comesOrGoes(generator, file string, outputs []model.Output, was, is bool) error {
	for _, o := range outputs {
		if o.Part.Allows(was, is) {
			return nil
		}
	}

	var may []string
	for _, o := range outputs {
		may = append(may, o.Part.Allowed())
	}

	slices.Sort(may)

	return fmt.Errorf("%s writes %s, which it may only %s", generator, file,
		strings.Join(slices.Compact(may), " or "))
}

// checkChange fails unless generator, whose outputs name file and none owns it
// whole, may change it from before to after. A generator that holds a
// normalizer's claim on the file may change anything of it but what others,
// the outputs of other generators that name it, own; any other may change only
// what its outputs own. Of what others own, a generator may change only what
// it floors, and only by raising a value, as checkFloors says.
func checkChange(
	generator, file string, outputs []model.Output, others map[string][]model.Output,
	before, after string, s scope,
) error {
	if err := checkFloors(generator, file, outputs, others, before, after, s); err != nil {
		return err
	}

	if slices.ContainsFunc(outputs, func(o model.Output) bool { return o.Part.Normalizes() }) {
		return checkNormalizer(generator, file, outputs, others, before, after)
	}

	for _, o := range outputs {
		was, err := o.Part.Mask(before)
		if err != nil {
			return fmt.Errorf("%s before %s: %w", file, generator, err)
		}

		is, err := o.Part.Mask(after)
		if err != nil {
			return fmt.Errorf("%s after %s: %w", file, generator, err)
		}

		before, after = was.Text, is.Text
	}

	if before != after {
		parts := make([]string, 0, len(outputs))
		for _, o := range outputs {
			parts = append(parts, o.Part.String())
		}

		return fmt.Errorf("%s changes %s outside what it owns of it, %s",
			generator, file, strings.Join(parts, ", "))
	}

	return nil
}

// checkNormalizer fails unless generator, whose outputs name file and include
// a normalizer's claim on it, changed from before to after nothing others own
// but what its floors may raise: no file another writes whole, and no part
// another owns beyond what that part's Keeps allows.
func checkNormalizer(
	generator, file string, outputs []model.Output, others map[string][]model.Output,
	before, after string,
) error {
	choosesPins := slices.ContainsFunc(outputs, func(o model.Output) bool {
		return o.Part.ChoosesValues()
	})
	for _, name := range sortedKeys(others) {
		for _, o := range others[name] {
			// A floor owns nothing, so it holds no normalizer back.
			if o.Floor {
				continue
			}

			if o.Kind == model.Exclusive {
				return fmt.Errorf("%s changes %s, which %s writes whole", generator, file, name)
			}

			was, err := o.Part.Mask(before)
			if err != nil {
				return fmt.Errorf("%s before %s: %w", file, generator, err)
			}

			is, err := o.Part.Mask(after)
			if err != nil {
				return fmt.Errorf("%s after %s: %w", file, generator, err)
			}

			kept := is.Values
			if floored(outputs, o.Part) {
				// checkFloors has held each raised value to a rise.
				if kept, _, err = o.Part.Rises(was.Values, is.Values); err != nil {
					return fmt.Errorf("%s floors %s of %s: %w", generator, o.Part, file, err)
				}
			}

			if !o.Part.Keeps(was.Values, kept, choosesPins) {
				return fmt.Errorf("%s changes %s of %s, which %s owns",
					generator, o.Part, file, name)
			}
		}
	}

	return nil
}

// checkFloors fails unless each floor of outputs, generator's outputs that name
// file, changed its part from before to after only by raising values that
// another generator, among others, owns: no value lowered or chosen otherwise,
// added or dropped, and none raised that no other generator owns, which only a
// check that sees every declaration, as s says, can tell. A floor that shares
// its generator with a normalizer leaves the adding and dropping to the
// normalizer's claim, which checkChange holds.
func checkFloors(
	generator, file string, outputs []model.Output, others map[string][]model.Output,
	before, after string, s scope,
) error {
	normalizes := slices.ContainsFunc(outputs, func(o model.Output) bool {
		return o.Part.Normalizes()
	})

	for _, f := range outputs {
		if !f.Floor {
			continue
		}

		was, err := f.Part.Mask(before)
		if err != nil {
			return fmt.Errorf("%s before %s: %w", file, generator, err)
		}

		is, err := f.Part.Mask(after)
		if err != nil {
			return fmt.Errorf("%s after %s: %w", file, generator, err)
		}

		kept, rose, err := f.Part.Rises(was.Values, is.Values)
		if err != nil {
			return fmt.Errorf("%s floors %s of %s: %w", generator, f.Part, file, err)
		}

		if !normalizes && !slices.Equal(kept, was.Values) {
			return fmt.Errorf("%s floors %s of %s, and adds or drops a value of it",
				generator, f.Part, file)
		}

		if s == own {
			continue
		}

		for _, name := range rose {
			if !ownedByAnother(f.Part, name, others, was.Values) {
				return fmt.Errorf("%s raises the %s %s of %s, which no other output owns",
					generator, f.Part.Owns(), name, file)
			}
		}
	}

	return nil
}

// floored reports whether outputs hold a floor of part.
func floored(outputs []model.Output, part model.Part) bool {
	return slices.ContainsFunc(outputs, func(o model.Output) bool {
		return o.Floor && o.Part.String() == part.String()
	})
}

// ownedByAnother reports whether an output of others that is no floor claims
// part, as a floor of it names it, and so owns name, a value of it in was.
func ownedByAnother(
	part model.Part, name string, others map[string][]model.Output,
	was []model.Value,
) bool {
	if !slices.ContainsFunc(was, func(v model.Value) bool { return v.Name == name }) {
		return false
	}

	for _, outputs := range others {
		if slices.ContainsFunc(outputs, func(o model.Output) bool {
			return !o.Floor && o.Kind == model.Shared && o.Part.String() == part.String()
		}) {
			return true
		}
	}

	return false
}

// Resolve returns outputs with the Paths of each that has Beside joined to
// each directory a marker it finds is in, in any of dirs: the files each names
// in them. It fails on an output InModule, which InDir has not placed.
func Resolve(
	ctx context.Context, outputs []model.Output, dirs ...tree.Tree,
) ([]model.Output, error) {
	resolved := slices.Clone(outputs)
	for i, o := range resolved {
		if o.InModule {
			return nil, fmt.Errorf("%v: InDir gave no directory to its module", o.Paths)
		}

		if o.Beside == "" {
			continue
		}

		var found []string

		for _, dir := range dirs {
			markers, err := dir.Glob(ctx, o.Beside)
			if err != nil {
				return nil, err
			}

			for _, m := range markers {
				if d := path.Dir(m); !slices.Contains(found, d) {
					found = append(found, d)
				}
			}
		}

		slices.Sort(found)

		var paths []string

		for _, d := range found {
			for _, p := range o.Paths {
				paths = append(paths, path.Join(d, p))
			}
		}

		resolved[i].Paths, resolved[i].Beside = paths, ""
	}

	return resolved, nil
}

// covered returns the files cs changes that outputs name, each with the outputs
// that name it.
func covered(
	ctx context.Context, cs tree.Changes, outputs []model.Output,
) (map[string][]model.Output, error) {
	byFile := map[string][]model.Output{}

	for _, o := range outputs {
		// An empty Include would keep every file.
		if len(o.Paths) == 0 {
			continue
		}

		files, err := cs.Changed(ctx, o.Paths, nil)
		if err != nil {
			return nil, err
		}

		for _, file := range files {
			byFile[file] = append(byFile[file], o)
		}
	}

	return byFile, nil
}

// contents returns file before and after cs, empty where it does not exist.
func contents(
	ctx context.Context, cs tree.Changes, file string,
) (before, after string, err error) {
	read := func(dir tree.Tree) (string, error) {
		exists, existsErr := dir.Exists(ctx, file)
		if existsErr != nil || !exists {
			return "", existsErr
		}

		return dir.Contents(ctx, file)
	}
	if before, err = read(cs.Before()); err != nil {
		return "", "", fmt.Errorf("read %s before: %w", file, err)
	}

	if after, err = read(cs.After()); err != nil {
		return "", "", fmt.Errorf("read %s after: %w", file, err)
	}

	return before, after, nil
}

// sortedKeys returns m's keys, sorted.
func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}

	slices.Sort(keys)

	return keys
}
