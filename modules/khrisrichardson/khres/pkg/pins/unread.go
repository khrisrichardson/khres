// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package pins

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	"github.com/khrisrichardson/khres/modules/kptdev/krm-functions-catalog/pkg/krmignore"
)

// UnreadFiles stands, among the patterns a declaration.Files reads, for the files that hold a
// pin's marker and are of a kind that marker.Read does not read, but those the .krmignore
// ignores. Most workspaces have none.
const UnreadFiles = "pins:unread-files"

// unread finds a pin's marker at the start of a comment, in any language.
const unread = `(` + marker.Openers + `|')[ \t]*pin:[ \t]*pkg:`

// everyFile matches every file of a workspace.
const everyFile = "**/*"

// prose are the endings of the names of the files whose text shows a marker as an example: a
// document's, and an archive's of the files of a test.
var prose = []string{".md", ".markdown", ".mdx", ".rst", ".adoc", ".txt", ".txtar"}

//nolint:gochecknoinits // an owner registers its stand-in in init, as a database/sql driver does
func init() {
	discovery.Register(&discovery.Discovery{
		StandsIn: UnreadFiles,
		From:     []string{krmignore.File},
		Within:   []string{everyFile},
		Find:     unreadPatterns,
		Optional: true,
	})
}

// unreadPatterns returns the pattern of each file unreadFiles returns.
func unreadPatterns(ctx context.Context, source tree.Tree) ([]string, error) {
	files, err := unreadFiles(ctx, source)

	return tree.EachExactly(files), err
}

// unreadFiles returns the files that UnreadFiles stands for, sorted.
func unreadFiles(ctx context.Context, source tree.Tree) ([]string, error) {
	ignore, err := krmIgnore(ctx, source)
	if err != nil {
		return nil, err
	}

	matches, err := source.Search(ctx, unread, []string{everyFile})
	if err != nil {
		return nil, fmt.Errorf("find the markers that are not read: %w", err)
	}

	var files []string

	for _, m := range matches {
		if !ignore.Ignored(m.File) && !marker.Reads(m.File) &&
			!slices.Contains(prose, strings.ToLower(path.Ext(m.File))) {
			files = append(files, m.File)
		}
	}

	slices.Sort(files)

	return slices.Compact(files), nil
}

// Misread returns the files of source that hold a pin's marker, but those .krmignore lists and
// Go's tests, and each of their markers that is not read: one that is malformed, stands beside
// no value of its own or is inside a string, or any in a file of a kind that is not read.
func Misread(
	ctx context.Context, source tree.Tree,
) (examined []string, found []Mismark, err error) {
	files, err := filesHolding(ctx, source, marker.Key.Search())
	if err != nil {
		return nil, nil, err
	}

	err = eachFile(ctx, source, files, func(file, contents string) error {
		examined = append(examined, file)

		lines, wrong := marker.InText(file, contents)
		if wrong != nil {
			found = append(found, Mismark{File: file, Message: wrong.Error()})
		}

		for _, line := range lines {
			found = append(found, Mismark{File: file, Message: fmt.Sprintf("%s: line %d: a pin's "+
				"marker inside a string is not read: give the version to a variable outside it, "+
				"with the marker there", file, line)})
		}

		return nil
	})
	if err != nil {
		return nil, nil, err
	}

	others, err := unreadFiles(ctx, source)
	if err != nil {
		return nil, nil, err
	}

	for _, file := range others {
		examined = append(examined, file)
		found = append(found, Mismark{File: file, Message: file + ": it holds a pin's marker, and " +
			"no pin is read in a file of this kind: move the pin to a file of one that is, or list " +
			"the file in " + krmignore.File})
	}

	return examined, found, nil
}
