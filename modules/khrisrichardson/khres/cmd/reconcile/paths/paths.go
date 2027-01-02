// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package paths judges whether what a workspace's generators and checks declare is there, and
// whether it is all that Dagger gives them, for the module's Paths check, from any tree. Which
// generators and checks there are, and what Dagger gives each, its caller says.
package paths

import (
	"context"
	"fmt"
	"maps"
	"path"
	"reflect"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"
	daggertoml "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/dagger/toml"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/declarations"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
)

// Files is what the check reads: every file, since a declaration may name any, and the
// modules, whose generators and checks Dagger finds.
var Files = declaration.Files{Inputs: declaration.AllFiles, DaggerModules: true}

// Check is the check as a value.
var Check = &checks.Check{
	Name:  "reconcile paths",
	Files: model.Files(Files),
	Needs: "Dagger's list of the workspace's generators and checks",
}

// Own returns those of declared, by <module>/<function>, whose module is the workspace source's
// own, as its dagger.toml says. Another repository holds a pinned module to the paths it names,
// and it may name one that not every workspace has.
func Own(
	ctx context.Context, source tree.Tree, declared ownership.Declarations,
) (ownership.Declarations, error) {
	config, err := source.Contents(ctx, declaration.Config)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", declaration.Config, err)
	}

	elsewhere, err := daggertoml.Elsewhere(config)
	if err != nil {
		return nil, fmt.Errorf("find the pinned modules: %w", err)
	}

	own := maps.Clone(declared)
	maps.DeleteFunc(own, func(name string, _ model.Files) bool {
		module, _, _ := strings.Cut(name, "/")

		return elsewhere[module] != ""
	})

	return own, nil
}

// Judge returns the judgment of the literal paths declared, what each generator and
// check declares by its name, names: it finds each that is not in source, at the path.
// The judgment examines those that are files there, or not there, and directories are
// the rest, which the check examined too. Its error is why it could not look.
func Judge(
	ctx context.Context, source tree.Tree, declared ownership.Declarations,
) (judgment *checks.Judgment, directories []string, err error) {
	named, missing, err := discovery.Unmatched(ctx, source, declared)
	if err != nil {
		return nil, nil, err
	}

	held, err := source.Glob(ctx, "**")
	if err != nil {
		return nil, nil, fmt.Errorf("find the directories: %w", err)
	}

	files, directories := byKind(named, held)
	judgment = &checks.Judgment{Kind: outcome.KindFile, Examined: files}

	for _, m := range missing {
		judgment.Found = append(judgment.Found, checks.Finding{
			URI: m.Path, Rule: "path-not-there", Message: m.Error(),
		})
	}

	return judgment, directories, nil
}

// AddConfig has judgment examine the workspace's configuration when neither it nor directories
// holds anything. The configuration says which modules are the workspace's own, so one whose
// modules are all pinned, or name no literal path, was looked at and has nothing amiss.
func AddConfig(judgment *checks.Judgment, directories []string) {
	if len(judgment.Examined) == 0 && len(directories) == 0 {
		judgment.Examined = []string{declaration.Config}
	}
}

// AddNames adds to judgment files, the workspace's declarations.yaml files, as examined, and
// finds each of misnamed, the names in them that are no function's, at its file.
func AddNames(judgment *checks.Judgment, files []string, misnamed []declarations.Misnamed) {
	examine(judgment, files)

	for _, m := range misnamed {
		judgment.Found = append(judgment.Found, checks.Finding{
			URI: m.File, Rule: "function-not-there",
			Message: fmt.Sprintf("line %d names %s, which is no generator or check there, so what it "+
				"states holds for none", m.Line, m.Name),
		})
	}
}

// Undeclared returns a note for each function of declared, in the order of their names, whose
// module in source has one of files, the workspace's declarations.yaml files, beside it, and that
// is taken to read every file and the Git history, as one that nothing declares is: every change
// runs it. It is no finding, since a check may well be left so.
func Undeclared(
	ctx context.Context, source tree.Tree, declared ownership.Declarations, files []string,
) ([]string, error) {
	config, err := source.Contents(ctx, declaration.Config)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", declaration.Config, err)
	}

	dirs, err := daggertoml.Modules(config)
	if err != nil {
		return nil, fmt.Errorf("find the modules: %w", err)
	}

	all := model.Files{Inputs: model.AllFiles, History: true}

	var notes []string

	for _, name := range slices.Sorted(maps.Keys(declared)) {
		module, _, _ := strings.Cut(name, "/")
		file := path.Join(dirs[module], declaration.DataFile)

		if slices.Contains(files, file) && reflect.DeepEqual(declared[name], all) {
			notes = append(notes, fmt.Sprintf("every change runs %s, which %s does not declare",
				name, file))
		}
	}

	return notes, nil
}

// AddGiven adds to judgment the files of given as examined, and finds each of given that holds
// a file of source which the function's declaration, as declared has it, leaves out, at the first
// such file: a change to it changes what the function is given, and would not run it. A function
// that declared doesn't have is not judged. Its error is why it could not look.
func AddGiven(
	ctx context.Context, judgment *checks.Judgment, source tree.Tree,
	declared ownership.Declarations, given []declarations.Given,
) error {
	for _, g := range given {
		files, ok := declared[g.Function]
		if !ok {
			continue
		}

		examine(judgment, g.Files)

		read, err := reads(ctx, source, files)
		if err != nil {
			return fmt.Errorf("find what %s reads: %w", g.Function, err)
		}

		left := slices.DeleteFunc(slices.Clone(g.Files), func(file string) bool {
			_, ok := slices.BinarySearch(read, file)

			return ok
		})
		if len(left) == 0 {
			continue
		}

		which := left[0]
		if len(left) > 1 {
			which += fmt.Sprintf(" and %d more", len(left)-1)
		}

		judgment.Found = append(judgment.Found, checks.Finding{
			URI: left[0], Rule: "input-left-out",
			Message: fmt.Sprintf("%s is given %s by its argument %s, which its declaration leaves "+
				"out, so a change there would not run it: state it as an input, or have the "+
				"argument ignore it", g.Function, which, g.Argument),
		})
	}

	return nil
}

// examine adds files to what judgment examined, each once.
func examine(judgment *checks.Judgment, files []string) {
	judgment.Examined = slices.Concat(judgment.Examined, files)
	slices.Sort(judgment.Examined)
	judgment.Examined = slices.Compact(judgment.Examined)
}

// reads returns the files of source that f reads, sorted, with what its Discoveries find and the
// files of each item of its collection.
func reads(ctx context.Context, source tree.Tree, f model.Files) ([]string, error) {
	// A collection finds what all its items read, and as an item has it, f's Inputs follow.
	if f.Collection != "" {
		f.Inputs = slices.Concat([]string{f.Collection}, f.Inputs)
	}

	if len(f.Inputs) == 0 {
		return nil, nil
	}

	found, err := discovery.Discover(ctx, source, f.Inputs)
	if err != nil {
		return nil, err
	}

	files, err := source.Matching(ctx, discovery.WithDiscovered(f, found).Inputs)
	if err != nil {
		return nil, fmt.Errorf("find the files: %w", err)
	}

	return files, nil
}

// byKind returns the files among named, literal paths, and the directories, by
// held, every path of the workspace as Glob lists them, a directory
// with a slash at its end. A path that is not there counts as a file.
func byKind(named, held []string) (files, directories []string) {
	isDirectory := map[string]bool{".": true}

	for _, p := range held {
		if dir, ok := strings.CutSuffix(p, "/"); ok {
			isDirectory[dir] = true
		}
	}

	for _, p := range named {
		if isDirectory[path.Clean(p)] {
			directories = append(directories, p)
		} else {
			files = append(files, p)
		}
	}

	return files, directories
}
