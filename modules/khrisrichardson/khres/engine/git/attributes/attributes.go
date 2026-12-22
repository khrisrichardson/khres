// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package attributes reads which files a workspace's .gitattributes marks
// linguist-generated: the ones a generator writes, whose stale check, not a
// formatter or linter, decides whether they are right. The same list tells
// GitHub to collapse them in reviews, so there is one list.
//
// It rests on tree and the declaration model; its directory package reads a
// Dagger Directory the same way.
package attributes

import (
	"bufio"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// AuthoredYAMLIn returns the YAML files of source that no generator writes:
// the .yaml files and then the .yml, each sorted, but those
// the .gitattributes of source marks linguist-generated.
func AuthoredYAMLIn(ctx context.Context, source tree.Tree) ([]string, error) {
	return AuthoredIn(ctx, source, model.YAMLFiles...)
}

// AuthoredIn returns the files of source that patterns match that no generator
// writes: those of each pattern in turn, each sorted, but those the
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
// linguist-generated, sorted.
func generatedIn(ctx context.Context, source tree.Tree) ([]string, error) {
	ok, err := source.Exists(ctx, model.Attributes)
	if err != nil {
		return nil, fmt.Errorf("look for %s: %w", model.Attributes, err)
	}

	if !ok {
		return nil, nil
	}

	attrs, err := source.Contents(ctx, model.Attributes)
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

// Pattern returns the .gitattributes pattern that matches, from the file's
// directory, what include, an include pattern, matches: Generated reads it
// back as include. An include pattern is anchored, as Git anchors only a
// pattern with a slash.
func Pattern(include string) string {
	if strings.Contains(include, "/") {
		return include
	}

	return "/" + include
}
