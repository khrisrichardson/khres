// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package pins

import (
	"context"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
	"github.com/khrisrichardson/khres/modules/kptdev/krm-functions-catalog/pkg/krmignore"
	"github.com/khrisrichardson/khres/modules/kptdev/krm-functions-catalog/pkg/setters"
)

// Files stands, among the patterns a declaration.Files reads, for what Read
// reads that bears on its pins: the .krmignore, and each YAML file it does not
// ignore with a line that names a setter, of which a reader holds only those
// lines.
const Files = "pins:files"

// MarkedFiles stands, among the patterns a declaration.Files reads, for what
// Marked, MarkedAlone and Markers read: the .krmignore, the update policy, which names the
// mirrors, and each YAML, Go, TOML and HCL file, shell script, Dockerfile and unit of systemd
// with a line that marks a pin or names a setter, but those the .krmignore ignores and Go's
// tests. A reader holds each whole, since a Go file is read only whole.
const MarkedFiles = "pins:marked-files"

//nolint:gochecknoinits // an owner registers its stand-in in init, as a database/sql driver does
func init() {
	discovery.Register(&discovery.Discovery{
		StandsIn: Files,
		From:     Patterns,
		Find:     pinnedFiles,
		Holds:    heldLines,
	})
	discovery.Register(&discovery.Discovery{
		StandsIn: MarkedFiles,
		From:     MarkedPatterns,
		Find:     markedFiles,
	})
}

// markedFiles returns the .krmignore, the update policy and every file Marked reads.
func markedFiles(ctx context.Context, source tree.Tree) ([]string, error) {
	found, err := filesHolding(ctx, source, holdsPin.String())
	if err != nil {
		return nil, err
	}

	found = append(tree.EachExactly(found), krmignore.File, policy.File)
	slices.Sort(found)

	return slices.Compact(found), nil
}

// pinnedFiles returns the .krmignore and every YAML file of source that it does
// not ignore with a line that names a setter, the files Read reads its pins
// from, or fails on.
func pinnedFiles(ctx context.Context, source tree.Tree) ([]string, error) {
	ignore, err := krmIgnore(ctx, source)
	if err != nil {
		return nil, err
	}

	files, err := tree.Holding(ctx, source, setters.Default.Search(), declaration.YAMLFiles)
	if err != nil {
		return nil, err
	}

	out := []string{krmignore.File}

	for _, file := range files {
		if !ignore.Ignored(file) {
			out = append(out, tree.Exactly(file))
		}
	}

	slices.Sort(out)

	return slices.Compact(out), nil
}

// heldLines returns what a reader of the pins holds of each of files: the
// .krmignore whole, when there is one, and of each YAML file the lines that
// name a setter, in order. Read reads each such line alone, and records no
// line's number, so the pins those lines give are all the pins the files give.
func heldLines(ctx context.Context, source tree.Tree, files []string) (map[string]string, error) {
	out := map[string]string{}

	var yamls []string

	for _, file := range files {
		if file != krmignore.File {
			out[file] = ""
			yamls = append(yamls, tree.Exactly(file))

			continue
		}

		exists, err := source.Exists(ctx, file)
		if err != nil {
			return nil, err
		}

		if !exists {
			continue
		}

		contents, err := source.Contents(ctx, file)
		if err != nil {
			return nil, err
		}

		out[file] = contents
	}

	if len(yamls) == 0 {
		return out, nil
	}

	matches, err := source.Search(ctx, setters.Default.Search(), yamls)
	if err != nil {
		return nil, err
	}

	for _, m := range matches {
		lines := m.Lines
		if !strings.HasSuffix(lines, "\n") {
			lines += "\n"
		}

		out[m.File] += lines
	}

	return out, nil
}
