// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package ownership holds the generators of a workspace to what each declares
// it writes: what a generator changes beyond its declared outputs, and which
// files, or parts of files, two generators both claim to write.
//
// It rests on workspace.
package ownership

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"

	"dagger.io/dagger/core"
	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/workspace"
)

// Generators are the generators of a workspace, each by its name,
// <module>/<function>, with what it declares.
type Generators map[string]workspace.Files

// Check fails unless every change of cs is one generator may make: to a file an
// output of its own names, and, for a file it shares, to what it owns of it.
func (g Generators) Check(ctx context.Context, generator string, cs *core.Changeset) error {
	f, ok := g[generator]
	if !ok {
		return fmt.Errorf("%s declares no Files", generator)
	}

	writes, err := resolve(ctx, f.Writes, cs.Before(), cs.After())
	if err != nil {
		return err
	}

	var all []string
	for _, o := range writes {
		all = append(all, o.Paths...)
	}

	undeclared, err := changed(ctx, cs.Filter(core.ChangesetFilterOpts{Exclude: all}))
	if err != nil {
		return err
	}

	if len(undeclared) > 0 {
		var every []string
		if every, err = changed(ctx, cs); err != nil {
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
		if err := g.checkFile(ctx, generator, cs, file, byFile[file]); err != nil {
			return err
		}
	}

	return nil
}

// checkFile checks the change cs makes to file, which outputs of generator name.
func (g Generators) checkFile(
	ctx context.Context, generator string, cs *core.Changeset, file string, outputs []workspace.Output,
) error {
	exclusive := func(o workspace.Output) bool { return o.Kind == workspace.Exclusive }
	if slices.ContainsFunc(outputs, exclusive) {
		return nil
	}

	if !slices.ContainsFunc(outputs, func(o workspace.Output) bool { return !o.Part.Lifecycle() }) {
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

	others := map[string][]workspace.Output{}

	if slices.ContainsFunc(outputs, func(o workspace.Output) bool { return o.Part.Normalizes() }) {
		for _, name := range sortedKeys(g) {
			if name == generator {
				continue
			}

			writes, err := resolve(ctx, g[name].Writes, cs.Before(), cs.After())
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

	return checkChange(generator, file, outputs, others, before, after)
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
func comesOrGoes(generator, file string, outputs []workspace.Output, was, is bool) error {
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
// what its outputs own.
func checkChange(
	generator, file string, outputs []workspace.Output, others map[string][]workspace.Output,
	before, after string,
) error {
	if slices.ContainsFunc(outputs, func(o workspace.Output) bool { return o.Part.Normalizes() }) {
		choosesPins := slices.ContainsFunc(outputs, func(o workspace.Output) bool {
			return o.Part.ChoosesPins()
		})
		for _, name := range sortedKeys(others) {
			for _, o := range others[name] {
				if o.Kind == workspace.Exclusive {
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

				if !o.Part.Keeps(was.Values, is.Values, choosesPins) {
					return fmt.Errorf("%s changes %s of %s, which %s owns",
						generator, o.Part, file, name)
				}
			}
		}

		return nil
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

// resolve returns outputs with the Paths of each that has Beside joined to
// each directory a marker it finds is in, in any of dirs.
func resolve(
	ctx context.Context, outputs []workspace.Output, dirs ...*core.Directory,
) ([]workspace.Output, error) {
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
	ctx context.Context, cs *core.Changeset, outputs []workspace.Output,
) (map[string][]workspace.Output, error) {
	byFile := map[string][]workspace.Output{}

	for _, o := range outputs {
		// An empty Include would keep every file.
		if len(o.Paths) == 0 {
			continue
		}

		files, err := changed(ctx, cs.Filter(core.ChangesetFilterOpts{Include: o.Paths}))
		if err != nil {
			return nil, err
		}

		for _, file := range files {
			byFile[file] = append(byFile[file], o)
		}
	}

	return byFile, nil
}

// changed returns the paths cs adds, modifies or removes, sorted.
func changed(ctx context.Context, cs *core.Changeset) ([]string, error) {
	var all []string

	for _, list := range []func(context.Context) ([]string, error){
		cs.AddedPaths, cs.ModifiedPaths, cs.RemovedPaths,
	} {
		paths, err := list(ctx)
		if err != nil {
			return nil, fmt.Errorf("list changes: %w", err)
		}

		all = append(all, paths...)
	}

	slices.Sort(all)

	return slices.Compact(all), nil
}

// contents returns file before and after cs, empty where it does not exist.
func contents(
	ctx context.Context, cs *core.Changeset, file string,
) (before, after string, err error) {
	read := func(dir *core.Directory) (string, error) {
		exists, existsErr := dir.Exists(ctx, file)
		if existsErr != nil || !exists {
			return "", existsErr
		}

		return dir.File(file).Contents(ctx)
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
