// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package workspace reads this workspace for the engine: which files are its
// sources, which of those a generator writes, and which directories are its
// Dagger modules.
//
// It is a Go package, not a Dagger module, so a function can pass it a
// callback. Its types are the core API's, which every module's unified client
// bindings alias.
package workspace

import (
	"bufio"
	"context"
	"fmt"
	"slices"
	"strings"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/tree"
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
