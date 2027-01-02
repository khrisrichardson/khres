// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package directive

import (
	"context"
	"fmt"
	"go/build"
	"io"
	"maps"
	"path"
	"slices"
	"strings"

	"golang.org/x/mod/module"

	gomodule "github.com/khrisrichardson/khres/modules/golang/go/pkg/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// Repository is a repository's Go modules, and what says which of them are libraries.
type Repository struct {
	// Mods are the contents of each go.mod, by its directory.
	Mods map[string][]byte
	// Published are the directories of the modules that no other requires, that have no
	// program, and that have a package another repository can import.
	Published []string
	// Programs are those of the modules that no other requires and that have both, each with
	// how many such packages it has. They are not libraries here, though one may be published
	// as one.
	Programs map[string]int
}

// Read returns the repository whose modules are mods, the contents of each go.mod of source
// by its directory. It reads the package clause and the build constraint of each Go file of
// the modules that another repository could require and none here does.
func Read(ctx context.Context, source tree.Tree, mods map[string][]byte) (*Repository, error) {
	files, err := parse(mods)
	if err != nil {
		return nil, err
	}

	repository := &Repository{Mods: mods, Programs: map[string]int{}}

	// A module path that go get can't fetch, such as dagger/tool, is nobody else's to require.
	open := maps.Clone(files)
	for _, dir := range requiredDirs(files) {
		delete(open, dir)
	}

	var globs []string

	for dir, f := range open {
		if module.CheckPath(f.Module.Mod.Path) != nil {
			delete(open, dir)

			continue
		}

		globs = append(globs, path.Join(tree.Exactly(dir), gomodule.GoSources))
	}

	if len(globs) == 0 {
		return repository, nil
	}

	slices.Sort(globs)

	matches, err := source.Search(ctx, `^(package |//go:build )`, globs)
	if err != nil {
		return nil, fmt.Errorf("find the packages: %w", err)
	}

	packages, err := packagesOf(headers(matches))
	if err != nil {
		return nil, err
	}

	programs, importable := map[string]bool{}, map[string]int{}

	for _, dir := range slices.Sorted(maps.Keys(packages)) {
		// Of takes a file, and a package's directory may be one that Go ignores.
		mod, ok := gomodule.Of(path.Join(dir, "a.go"), files)
		if !ok || open[mod] == nil {
			continue
		}

		switch below := strings.TrimPrefix(strings.TrimPrefix(dir, mod), "/"); {
		case packages[dir] == "main":
			programs[mod] = true
		case !slices.Contains(
			strings.Split(path.Join(open[mod].Module.Mod.Path, below), "/"), "internal"):
			importable[mod]++
		}
	}

	for _, mod := range slices.Sorted(maps.Keys(importable)) {
		if programs[mod] {
			repository.Programs[mod] = importable[mod]
		} else {
			repository.Published = append(repository.Published, mod)
		}
	}

	return repository, nil
}

// headers returns what is above and at the package clause of each Go file but tests, as far
// as matches, its package clauses and build constraints, have it.
func headers(matches []tree.Match) map[string]string {
	found, clause := map[string]string{}, map[string]bool{}

	for _, m := range matches {
		if clause[m.File] || strings.HasSuffix(m.File, "_test.go") {
			continue
		}

		found[m.File] += m.Lines + "\n"
		clause[m.File] = strings.HasPrefix(m.Lines, "package ")
	}

	maps.DeleteFunc(found, func(file, _ string) bool { return !clause[file] })

	return found
}

// packagesOf returns the name of the package in each directory of files, the headers of Go
// files by their paths, of those that a build without tags includes.
func packagesOf(files map[string]string) (map[string]string, error) {
	packages := map[string]string{}

	for file, header := range files {
		ok, err := built(file, header)
		if err != nil {
			return nil, err
		}

		if !ok {
			continue
		}

		_, clause, _ := strings.Cut("\n"+header, "\npackage ")
		packages[path.Dir(file)] = strings.Fields(clause)[0]
	}

	return packages, nil
}

// built reports whether a build for Linux, macOS or Windows without tags includes file,
// whose header is header. None includes one that says //go:build ignore, as a library has
// for a generator of its own.
func built(file, header string) (bool, error) {
	for _, platform := range []string{"linux", "darwin", "windows"} {
		b := build.Default
		b.GOOS, b.GOARCH, b.CgoEnabled, b.BuildTags = platform, "amd64", true, nil
		b.JoinPath = path.Join
		b.OpenFile = func(string) (io.ReadCloser, error) {
			return io.NopCloser(strings.NewReader(header)), nil
		}

		ok, err := b.MatchFile(path.Dir(file), path.Base(file))
		if err != nil {
			return false, fmt.Errorf("read the build constraint of %s: %w", file, err)
		}

		if ok {
			return true, nil
		}
	}

	return false, nil
}
