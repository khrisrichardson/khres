// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package workspace reads this workspace for the engine: which files are its
// sources, which of those a generator writes, and which directories are Go
// modules, with a way to run a step in each at once. It registers the kind of
// part it owns, a go.mod's workspace replaces, with declaration.RegisterPart,
// as the package that owns any other kind registers its own.
//
// It is a Go package, not a Dagger module, so a function can pass it a
// callback. Its types are the core API's, which every module's unified client
// bindings alias.
package workspace

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
	"sync"

	"golang.org/x/mod/modfile"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/tree"
	treedirectory "github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/tree/directory"
)

// Sources returns the workspace's files: everything but .git and what
// .gitignore ignores.
func Sources(ws *core.Workspace) *core.Directory {
	return ws.Directory("/", core.WorkspaceDirectoryOpts{
		Exclude:   []string{".git"},
		Gitignore: true,
	})
}

// Repository returns the files of source that a pin transformer is built from:
// all but any .dagger directory or node_modules directory. A .dagger directory
// holds a Dagger module's code, which never affects a transformer, and
// node_modules holds npm installs, which belong in containers; leaving both out
// keeps an edit to either from invalidating the build.
func Repository(source *core.Directory) *core.Directory {
	return source.Filter(core.DirectoryFilterOpts{
		Exclude: []string{"**/.dagger", "**/node_modules"},
	})
}

// WithoutGenerated returns dir without the files its .gitattributes marks
// linguist-generated: the ones a generator writes, whose stale check, not a
// formatter or linter, decides whether they are right. The same list tells
// GitHub to collapse them in reviews, so there is one list. A tree with no
// .gitattributes, or one that marks nothing, has no generated files, so it is
// returned whole.
func WithoutGenerated(ctx context.Context, dir *core.Directory) (*core.Directory, error) {
	ok, err := dir.Exists(ctx, declaration.Attributes)
	if err != nil {
		return nil, fmt.Errorf("look for %s: %w", declaration.Attributes, err)
	}

	if !ok {
		return dir, nil
	}

	attrs, err := dir.File(declaration.Attributes).Contents(ctx)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", declaration.Attributes, err)
	}

	patterns := Generated(attrs)
	if len(patterns) == 0 {
		return dir, nil
	}

	return dir.Filter(core.DirectoryFilterOpts{Exclude: patterns}), nil
}

// Authored returns the files in dir matching pattern that no generator
// writes: the ones a formatter or linter should look at.
func Authored(ctx context.Context, dir *core.Directory, pattern string) ([]string, error) {
	authored, err := WithoutGenerated(ctx, dir)
	if err != nil {
		return nil, err
	}

	files, err := authored.Glob(ctx, pattern)
	if err != nil {
		return nil, fmt.Errorf("find %s: %w", pattern, err)
	}

	return files, nil
}

// AuthoredYAML returns the YAML files of dir that no generator writes, the
// .yaml files and then the .yml.
func AuthoredYAML(ctx context.Context, dir *core.Directory) ([]string, error) {
	var out []string

	for _, pattern := range declaration.YAMLFiles {
		files, err := Authored(ctx, dir, pattern)
		if err != nil {
			return nil, err
		}

		out = append(out, files...)
	}

	return out, nil
}

// AuthoredYAMLIn returns the YAML files of source that no generator writes, as
// AuthoredYAML does: the .yaml files and then the .yml, each sorted, but those
// the .gitattributes of source marks linguist-generated.
func AuthoredYAMLIn(ctx context.Context, source tree.Tree) ([]string, error) {
	return AuthoredIn(ctx, source, declaration.YAMLFiles...)
}

// AuthoredIn returns the files of source that patterns match, as Authored
// does for one: those of each pattern in turn, each sorted, but those the
// .gitattributes of source marks linguist-generated.
func AuthoredIn(ctx context.Context, source tree.Tree, patterns ...string) ([]string, error) {
	generated, err := generatedIn(ctx, source)
	if err != nil {
		return nil, err
	}

	var out []string

	for _, pattern := range patterns {
		files, err := source.Glob(ctx, pattern)
		if err != nil {
			return nil, err
		}

		out = append(out, slices.DeleteFunc(files, func(file string) bool {
			_, found := slices.BinarySearch(generated, file)

			return found
		})...)
	}

	return out, nil
}

// generatedIn returns the files of source that its .gitattributes marks
// linguist-generated, sorted: those WithoutGenerated leaves out.
func generatedIn(ctx context.Context, source tree.Tree) ([]string, error) {
	ok, err := source.Exists(ctx, declaration.Attributes)
	if err != nil {
		return nil, fmt.Errorf("look for %s: %w", declaration.Attributes, err)
	}

	if !ok {
		return nil, nil
	}

	attrs, err := source.Contents(ctx, declaration.Attributes)
	if err != nil {
		return nil, err
	}

	patterns := Generated(attrs)
	if len(patterns) == 0 {
		return nil, nil
	}

	return source.Matching(ctx, patterns)
}

// Generated returns the patterns a .gitattributes file marks
// linguist-generated (set, or set to true), each as the include pattern that
// matches what Git matches from the file's directory.
func Generated(attrs string) []string {
	var patterns []string

	scanner := bufio.NewScanner(strings.NewReader(attrs))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 2 || strings.HasPrefix(fields[0], "#") {
			continue
		}

		for _, attr := range fields[1:] {
			if attr == "linguist-generated" || attr == "linguist-generated=true" {
				patterns = append(patterns, includePattern(fields[0]))

				break
			}
		}
	}

	return patterns
}

// includePattern returns the include pattern that matches what pattern, of a
// .gitattributes, matches from the file's directory: Git anchors a pattern with
// a slash there, as an include pattern is anchored with no leading slash, and
// matches one with none at any depth.
func includePattern(pattern string) string {
	if anchored, ok := strings.CutPrefix(pattern, "/"); ok {
		return anchored
	}

	if !strings.Contains(pattern, "/") {
		return "**/" + pattern
	}

	return pattern
}

// AttributesPattern returns the .gitattributes pattern that matches, from the
// file's directory, what include, an include pattern, matches: Generated reads
// it back as include. An include pattern is anchored, as Git anchors only a
// pattern with a slash.
func AttributesPattern(include string) string {
	if strings.Contains(include, "/") {
		return include
	}

	return "/" + include
}

// GoModule is a directory holding a go.mod.
type GoModule struct {
	// Path is the directory, relative to the source root ("." for the root).
	Path string
	// Module is its module path.
	Module string
	// GoVersion is the version its go directive declares, such as 1.27.4.
	GoVersion string
	// Requires are the module paths its require directives name, in the
	// order go.mod writes them.
	Requires []string
}

// GoModules lists the Go modules in src, sorted by path: each go.mod outside a
// vendor directory, as go work use -r finds them.
func GoModules(ctx context.Context, src *core.Directory) ([]GoModule, error) {
	return GoModulesIn(ctx, treedirectory.Tree{Directory: src})
}

// GoModulesIn lists the Go modules of source as GoModules lists those of a
// directory.
func GoModulesIn(ctx context.Context, source tree.Tree) ([]GoModule, error) {
	matches, err := source.Glob(ctx, "**/go.mod")
	if err != nil {
		return nil, fmt.Errorf("find go.mod files: %w", err)
	}

	matches = slices.DeleteFunc(matches, vendored)
	slices.Sort(matches)

	mods := make([]GoModule, 0, len(matches))
	for _, match := range matches {
		contents, err := source.Contents(ctx, match)
		if err != nil {
			return nil, err
		}

		m, err := goModule(match, contents)
		if err != nil {
			return nil, err
		}

		mods = append(mods, m)
	}

	return mods, nil
}

// goModule returns the module whose go.mod, at file, holds contents. A directive
// go.mod lacks leaves its field empty. It parses go.mod laxly, as a dependency's,
// since it reads only the module, go and require directives and a directive
// this golang.org/x/mod does not know yet should not fail it.
func goModule(file, contents string) (GoModule, error) {
	f, err := modfile.ParseLax(file, []byte(contents), nil)
	if err != nil {
		return GoModule{}, fmt.Errorf("parse %s: %w", file, err)
	}

	m := GoModule{Path: path.Dir(file)}
	if f.Module != nil {
		m.Module = f.Module.Mod.Path
	}

	if f.Go != nil {
		m.GoVersion = f.Go.Version
	}

	for _, r := range f.Require {
		m.Requires = append(m.Requires, r.Mod.Path)
	}

	return m, nil
}

// Each runs fn in every module at once and reports every failure, each prefixed
// with its module, not just the first.
//
// It does not bound the fan-out itself: the engine runs at most as many
// containers at once as it has CPUs (--oci-max-parallelism num-cpu) and queues
// the rest, a bound that holds across every check of a run. A bound here as
// well would leave CPUs idle while a check walks the modules a few at a time.
func Each(ctx context.Context, mods []GoModule, fn func(context.Context, GoModule) error) error {
	_, err := runEach(ctx, mods, func(ctx context.Context, m GoModule) (struct{}, error) {
		return struct{}{}, fn(ctx, m)
	})

	return err
}

// EachChange computes fn's diff in every module at once, and returns them
// merged onto src, or every failure: fn's own, or its diff's.
func EachChange(
	ctx context.Context, src *core.Directory, mods []GoModule,
	fn func(context.Context, GoModule) (*core.Changeset, error),
) (*core.Changeset, error) {
	results, err := runEach(ctx, mods, func(ctx context.Context, m GoModule) (*core.Changeset, error) {
		changes, err := fn(ctx, m)
		if err != nil {
			return nil, err
		}
		// Sync evaluates the diff now, so a module's failure is reported
		// as that module's.
		return changes.Sync(ctx)
	})
	if err != nil {
		return nil, err
	}

	return src.Changes(src).WithChangesets(results), nil
}

// runEach runs fn in every module at once, and returns the results in module
// order, or every failure sorted.
func runEach[T any](
	ctx context.Context, mods []GoModule, fn func(context.Context, GoModule) (T, error),
) ([]T, error) {
	var (
		mu      sync.Mutex
		errs    []error
		wg      sync.WaitGroup
		results = make([]T, len(mods))
	)
	for i, m := range mods {
		wg.Go(func() {
			result, err := fn(ctx, m)
			if err != nil {
				mu.Lock()

				errs = append(errs, fmt.Errorf("%s: %w", m.Path, err))
				mu.Unlock()

				return
			}

			results[i] = result
		})
	}

	wg.Wait()

	if len(errs) > 0 {
		slices.SortFunc(errs, func(a, b error) int { return strings.Compare(a.Error(), b.Error()) })

		return nil, errors.Join(errs...)
	}

	return results, nil
}

// vendorDirectory is the name Go gives a directory of vendored packages: go
// mod vendor writes one at a module's root, and go work use -r skips every
// directory of that name, so a go.mod inside one is never a module of its own.
const vendorDirectory = "vendor"

// vendored reports whether file lies in a vendor directory, whose go.mod Go
// never reads as a module of its own: go work use -r skips it, and go mod
// vendor writes none.
func vendored(file string) bool {
	return slices.Contains(strings.Split(path.Dir(file), "/"), vendorDirectory)
}
