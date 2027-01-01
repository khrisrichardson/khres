// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package declarations

import (
	"cmp"
	"context"
	"maps"
	"path"
	"slices"
	"strings"

	daggertoml "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/dagger/toml"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// Misnamed is a function that a DataFile states what it reads and writes for, and that is
// not there.
type Misnamed struct {
	// Name is the function's, as the file has it.
	Name string
	// File is the file's path, and Line the line of the name in it.
	File string
	Line int
}

// DataFiles returns the DataFiles of source, the workspace's own and the one beside each module
// that its dagger.toml records in source, and each function they name that is none of names, the
// workspace's generators and checks, each as <module>/<function>, those it skips among them. A
// name that is no function's states nothing, and the function it was meant for is taken to
// declare nothing. What a module from elsewhere names in its own file is for its own repository
// to judge.
func DataFiles(
	ctx context.Context, source tree.Tree, names []string,
) (files []string, misnamed []Misnamed, err error) {
	config, err := readConfig(ctx, source)
	if err != nil {
		return nil, nil, err
	}

	dirs, err := daggertoml.Modules(config)
	if err != nil {
		return nil, nil, err
	}

	// The names a module in each directory may be installed by.
	beside := map[string][]string{".": nil}

	for _, module := range slices.Sorted(maps.Keys(dirs)) {
		if dir := dirs[module]; dir != "." {
			beside[dir] = append(beside[dir], module)
		}
	}

	for _, dir := range slices.Sorted(maps.Keys(beside)) {
		file := path.Join(dir, model.DataFile)

		found, err := data(ctx, source, file)
		if err != nil {
			return nil, nil, err
		}

		if len(found) > 0 {
			files = append(files, file)
		}

		misnamed = append(misnamed, misnamedIn(found, beside[dir], names)...)
	}

	return files, misnamed, nil
}

// misnamedIn returns each function of found, what one DataFile states, that is none of names.
// modules are the names of the module that the file is beside, none for the workspace's own file,
// whose names each have their module's.
func misnamedIn(found map[string]stated, modules, names []string) []Misnamed {
	var out []Misnamed

	for name, of := range found {
		full := []string{name}
		if modules != nil {
			full = make([]string, 0, len(modules))
			for _, module := range modules {
				full = append(full, module+"/"+name)
			}
		}

		if !slices.ContainsFunc(full, func(name string) bool { return isOf(names, name) }) {
			out = append(out, Misnamed{Name: name, File: of.file, Line: of.line})
		}
	}

	slices.SortFunc(out, func(a, b Misnamed) int { return cmp.Compare(a.Line, b.Line) })

	return out
}

// isOf reports whether name, as the workspace's own DataFile has it, is that of one of names.
func isOf(names []string, name string) bool {
	module, own, _ := strings.Cut(name, "/")

	return slices.ContainsFunc(names, func(function string) bool {
		of, fn, _ := strings.Cut(function, "/")

		return of == module && states(own, fn)
	})
}
