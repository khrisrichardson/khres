// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
)

// sourcesName is the table of the tools built from source, and why each is.
const sourcesName = "sources"

// sourceReason begins the comment above the pin of a tool built from source,
// which says why it is.
const sourceReason = "# Built from source: "

// sourcePin finds, in an env.yaml, a pin of a commit, which a tool built from
// source is pinned by: its tag, then the tag's commit.
var sourcePin = regexp.MustCompile(`^([A-Z0-9_]+): \S+@sha1:[0-9a-f]{40}\b`)

// builtFromSource is a tool built from source: the directory of its module,
// whose env.yaml pins it, and why it is built from source.
type builtFromSource struct {
	dir    string
	reason string
}

// sourcesTable returns the tools built from source, each linked from a README
// in dir to its module, with why it is: what the comment above its pin says.
func (t *tables) sourcesTable(ctx context.Context, dir string) (string, error) {
	files, err := t.source.Glob(ctx, "**/"+envFile)
	if err != nil {
		return "", fmt.Errorf("find the %s files: %w", envFile, err)
	}

	var tools []builtFromSource

	for _, file := range files {
		contents, err := t.source.File(file).Contents(ctx)
		if err != nil {
			return "", fmt.Errorf("read %s: %w", file, err)
		}

		found, err := sourcesIn(file, contents)
		if err != nil {
			return "", err
		}

		tools = append(tools, found...)
	}

	if len(tools) == 0 {
		return "", nil
	}

	slices.SortFunc(tools, func(a, b builtFromSource) int {
		return strings.Compare(path.Base(a.dir), path.Base(b.dir))
	})

	var b strings.Builder
	b.WriteString("| Tool | Why it is built from source |\n| :--- | :--- |\n")

	for _, tool := range tools {
		link, err := linkTo(dir, "`"+path.Base(tool.dir)+"`", tool.dir, 0)
		if err != nil {
			return "", err
		}

		fmt.Fprintf(&b, "| %s | %s |\n", link, cell(tool.reason))
	}

	return b.String(), nil
}

// sourcesIn returns the tools built from source that file, an env.yaml, pins:
// one for each pin of a commit, with the reason the comment above it gives. A
// pin of a commit with no reason fails, so none is built from source unsaid.
func sourcesIn(file, contents string) ([]builtFromSource, error) {
	var (
		found   []builtFromSource
		comment []string
	)

	for line := range strings.Lines(contents) {
		line = strings.TrimRight(line, "\n")
		if strings.HasPrefix(line, "#") {
			comment = append(comment, line)

			continue
		}

		above := comment
		comment = nil

		m := sourcePin.FindStringSubmatch(line)
		if m == nil {
			continue
		}

		reason, ok := reasonOf(above)
		if !ok {
			return nil, fmt.Errorf("%s pins %s at a commit, as a tool built from source is, "+
				"with no comment above it saying why: write %q and the reason", file, m[1], sourceReason)
		}

		found = append(found, builtFromSource{dir: path.Dir(file), reason: reason})
	}

	return found, nil
}

// reasonOf returns the reason comment, lines of # comment above a pin, gives:
// what follows sourceReason on its first line, joined with the lines after it.
func reasonOf(comment []string) (string, bool) {
	if len(comment) == 0 || !strings.HasPrefix(comment[0], sourceReason) {
		return "", false
	}

	words := []string{strings.TrimPrefix(comment[0], sourceReason)}
	for _, line := range comment[1:] {
		words = append(words, strings.TrimSpace(strings.TrimPrefix(line, "#")))
	}

	reason := strings.TrimSuffix(strings.Join(words, " "), ".")

	return reason, reason != ""
}
