// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package directive checks the go directives of a repository's Go modules
// against `decision://a-library-names-the-oldest-go-its-dependencies-allow`: a
// library module names the oldest Go its dependencies allow, and no older than
// the oldest supported Go release at its first patch, so a consumer on any Go
// that its dependencies admit can build it. Every other module names the pinned
// toolchain's version.
//
// Library modules are found from the repository's files, never listed: a module
// that another requires by its path, or replaces a requirement with by its
// directory, and one with no program that has a package another repository can
// import.
package directive

import (
	"fmt"
	"go/version"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/mod/modfile"
)

// Violation is a module whose go directive names another release than the one
// its kind calls for: a library module's floor, or the pinned toolchain.
type Violation struct {
	// Dir is the module's directory, slash-separated, from the repository root.
	Dir string
	// Directive is its go directive, empty when it has none; Want the release it
	// must name.
	Directive, Want string
	// Library is set for a library module, whose Want is its floor.
	Library bool
	// SetBy is the module of a library's graph whose go directive sets Want,
	// empty when Want is the oldest supported release.
	SetBy string
}

// Reason says what is wrong with v's go directive, and why.
func (v Violation) Reason() string {
	named := "go " + v.Directive
	if v.Directive == "" {
		named = "no go directive, which Go reads as go 1.16"
	}

	if !v.Library {
		return fmt.Sprintf("%s, but a module that is no library names go %s, the pinned toolchain",
			named, v.Want)
	}

	why := "the oldest supported release"
	if v.SetBy != "" {
		why = "the go directive of " + v.SetBy + ", which it requires"
	}

	return fmt.Sprintf("%s, but a library module names go %s, %s", named, v.Want, why)
}

// Requirement is a module of a library module's graph and its go directive.
type Requirement struct {
	// Path is the module's path; Go its go directive.
	Path, Go string
}

// Graph returns the requirements go list -m prints, one per line as its path and
// its go directive, separated by a space. A line with no go directive is left
// out, as are blank lines.
func Graph(list string) []Requirement {
	var graph []Requirement

	for line := range strings.Lines(list) {
		modulePath, goVersion, ok := strings.Cut(strings.TrimSpace(line), " ")
		if ok && goVersion != "" {
			graph = append(graph, Requirement{Path: modulePath, Go: goVersion})
		}
	}

	return graph
}

// Floor returns the oldest supported Go release at its first patch, while
// toolchain, such as 1.27.5 or go1.27.5, as go env GOVERSION prints it, is the
// newest: 1.26.0. Go supports its two newest minor releases.
// It takes only a release a go directive can name.
func Floor(toolchain string) (string, error) {
	release := strings.TrimPrefix(toolchain, "go")

	lang := version.Lang("go" + release)
	if lang == "" || !modfile.GoVersionRE.MatchString(release) {
		return "", fmt.Errorf("%q is not a Go release", toolchain)
	}

	major, minor, ok := strings.Cut(strings.TrimPrefix(lang, "go"), ".")

	n, err := strconv.Atoi(minor)
	if !ok || err != nil || n < 1 {
		return "", fmt.Errorf("%q has no minor release before it", toolchain)
	}

	return fmt.Sprintf("%s.%d.0", major, n-1), nil
}

// Libraries returns the directories of the modules that another requires among mods, the
// contents of each go.mod by its directory, sorted. Repository finds the other libraries too.
func Libraries(mods map[string][]byte) ([]string, error) {
	return (&Repository{Mods: mods}).Libraries()
}

// Libraries returns the directories of r's library modules, sorted.
func (r *Repository) Libraries() ([]string, error) {
	files, err := parse(r.Mods)
	if err != nil {
		return nil, err
	}

	return r.libraryDirs(files), nil
}

// libraryDirs returns the directories of r's library modules, whose parsed go.mod files are
// files, sorted.
func (r *Repository) libraryDirs(files map[string]*modfile.File) []string {
	dirs := slices.Concat(requiredDirs(files), r.Published)
	slices.Sort(dirs)

	return slices.Compact(dirs)
}

// requiredDirs returns the directories of the modules among files that another requires,
// sorted.
func requiredDirs(files map[string]*modfile.File) []string {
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

// Check is Repository's Check, for the modules mods of which only those that another requires
// are libraries.
func Check(
	mods map[string][]byte, toolchain string, graphs map[string][]Requirement,
) ([]Violation, error) {
	return (&Repository{Mods: mods}).Check(toolchain, graphs)
}

// Check returns a Violation for each module of r whose go directive
// names another release than its kind calls for, while toolchain, as Floor
// reads it, is the newest. A library module names its floor: the higher of the
// oldest supported release and the highest go directive of graphs[dir], the
// requirements of the module at dir. Every other module names toolchain. It fails
// when a requirement's go directive is no Go release.
func (r *Repository) Check(
	toolchain string, graphs map[string][]Requirement,
) ([]Violation, error) {
	supported, err := Floor(toolchain)
	if err != nil {
		return nil, err
	}

	files, err := parse(r.Mods)
	if err != nil {
		return nil, err
	}

	libraries := r.libraryDirs(files)

	var violations []Violation

	for _, dir := range libraries {
		f := files[dir]
		floor, setBy := supported, ""

		for _, q := range graphs[dir] {
			if !modfile.GoVersionRE.MatchString(q.Go) {
				return nil, fmt.Errorf("%s requires %s, whose go directive is %q, not a Go release",
					dir, q.Path, q.Go)
			}

			if version.Compare("go"+q.Go, "go"+floor) > 0 {
				floor, setBy = q.Go, q.Path
			}
		}

		if got := goLine(f); got == "" || version.Compare("go"+got, "go"+floor) != 0 {
			violations = append(violations, Violation{
				Dir: dir, Directive: got, Want: floor, Library: true, SetBy: setBy,
			})
		}
	}

	pinned := strings.TrimPrefix(toolchain, "go")

	for _, dir := range slices.Sorted(maps.Keys(files)) {
		f := files[dir]
		if slices.Contains(libraries, dir) {
			continue
		}

		if got := goLine(f); got == "" || version.Compare("go"+got, "go"+pinned) != 0 {
			violations = append(violations, Violation{Dir: dir, Directive: got, Want: pinned})
		}
	}

	return violations, nil
}

// goLine is f's go directive, or empty when it has none: Go then reads go 1.16,
// which neither kind of module may name.
func goLine(f *modfile.File) string {
	if f.Go == nil {
		return ""
	}

	return f.Go.Version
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
