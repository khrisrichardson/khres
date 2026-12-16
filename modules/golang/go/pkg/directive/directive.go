// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package directive checks the go directives of a repository's library modules
// against `decision://a-library-builds-with-the-two-supported-go-releases`: a
// library module, one another Go module requires, names the oldest supported Go
// release at its first patch, so a consumer on either supported release can
// build it.
//
// Library modules are found from the require and replace directives of the
// repository's go.mod files, never from a path: a module another requires by
// its path, or that another replaces a requirement with by its directory.
package directive

import (
	"fmt"
	"go/version"
	"path"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/mod/modfile"
)

// Violation is a library module whose go directive names a newer release than
// the oldest supported one.
type Violation struct {
	// Dir is the module's directory, slash-separated, from the repository root.
	Dir string
	// Directive is its go directive; Floor the oldest supported release.
	Directive, Floor string
}

// String describes v, for a check's report.
func (v Violation) String() string {
	return fmt.Sprintf(
		"%s: go %s, but a library module builds with go %s, the oldest supported release",
		v.Dir, v.Directive, v.Floor)
}

// Floor returns the oldest supported Go release at its first patch, while
// toolchain, such as 1.27.5, is the newest: 1.26.0. Go supports its two newest
// minor releases.
func Floor(toolchain string) (string, error) {
	lang := version.Lang("go" + toolchain)
	if lang == "" {
		return "", fmt.Errorf("%q is not a Go release", toolchain)
	}

	major, minor, ok := strings.Cut(strings.TrimPrefix(lang, "go"), ".")

	n, err := strconv.Atoi(minor)
	if !ok || err != nil || n < 1 {
		return "", fmt.Errorf("%q has no minor release before it", toolchain)
	}

	return fmt.Sprintf("%s.%d.0", major, n-1), nil
}

// Libraries returns the directories of the library modules among mods, the
// contents of each go.mod by its directory, sorted.
func Libraries(mods map[string][]byte) ([]string, error) {
	files, err := parse(mods)
	if err != nil {
		return nil, err
	}

	return libraryDirs(files), nil
}

// libraryDirs returns the directories of the library modules among files,
// sorted.
func libraryDirs(files map[string]*modfile.File) []string {
	byPath := map[string]string{}
	for dir, f := range files {
		byPath[f.Module.Mod.Path] = dir
	}

	found := map[string]bool{}

	for dir, f := range files {
		for _, r := range f.Require {
			if lib, ok := byPath[r.Mod.Path]; ok && lib != dir {
				found[lib] = true
			}
		}

		for _, r := range f.Replace {
			// A replacement by a directory is relative to the go.mod that names it.
			if !modfile.IsDirectoryPath(r.New.Path) {
				continue
			}

			lib := path.Clean(path.Join(dir, r.New.Path))
			if _, ok := files[lib]; ok && lib != dir {
				found[lib] = true
			}
		}
	}

	dirs := make([]string, 0, len(found))
	for dir := range found {
		dirs = append(dirs, dir)
	}

	slices.Sort(dirs)

	return dirs
}

// Check returns a Violation for each library module among mods whose go
// directive names a newer release than the oldest supported one, while
// toolchain is the newest.
func Check(mods map[string][]byte, toolchain string) ([]Violation, error) {
	floor, err := Floor(toolchain)
	if err != nil {
		return nil, err
	}

	files, err := parse(mods)
	if err != nil {
		return nil, err
	}

	var violations []Violation

	for _, dir := range libraryDirs(files) {
		f := files[dir]
		if f.Go == nil {
			continue
		}

		if version.Compare("go"+f.Go.Version, "go"+floor) > 0 {
			violations = append(violations, Violation{Dir: dir, Directive: f.Go.Version, Floor: floor})
		}
	}

	return violations, nil
}

// parse returns each go.mod of mods parsed, by its directory, which must name
// its module.
func parse(mods map[string][]byte) (map[string]*modfile.File, error) {
	files := make(map[string]*modfile.File, len(mods))

	for dir, contents := range mods {
		// Parse, not ParseLax, which drops replace directives.
		f, err := modfile.Parse(path.Join(dir, "go.mod"), contents, nil)
		if err != nil {
			return nil, fmt.Errorf("parse %s/go.mod: %w", dir, err)
		}

		if f.Module == nil {
			return nil, fmt.Errorf("%s/go.mod names no module", dir)
		}

		files[path.Clean(dir)] = f
	}

	return files, nil
}
