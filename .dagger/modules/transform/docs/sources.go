// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package docs

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"

	mdtable "github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/markdown/table"

	"dagger/transform/marked"
)

// sourcesName is the table of the tools built from source, and why each is.
const sourcesName = "sources"

// sourceReason begins the comment above the pin of a tool built from source,
// which says why it is.
const sourceReason = "# Built from source: "

// builtFromSource is a tool built from source: the directory of its module,
// which pins it, and why it is built from source.
type builtFromSource struct {
	dir    string
	reason string
}

// sourcesTable returns the tools built from source, each linked from a README
// in dir to its module, with why it is: what the comment above its pin says.
func (t *tables) sourcesTable(ctx context.Context, dir string) (string, error) {
	pins, err := t.markedPins(ctx)
	if err != nil {
		return "", err
	}

	tools, err := sourcesIn(pins)
	if err != nil {
		return "", err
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
		link, err := mdtable.Link(dir, "`"+path.Base(tool.dir)+"`", tool.dir, 0)
		if err != nil {
			return "", err
		}

		fmt.Fprintf(&b, "| %s | %s |\n", link, mdtable.Cell(tool.reason))
	}

	return b.String(), nil
}

// sourcesIn returns the tools built from source that pins pin: one for each Git
// tag or branch pinned at a commit, with the reason the comment above it gives.
// One with no reason fails, so none is built from source unsaid.
func sourcesIn(pins []marked.Pin) ([]builtFromSource, error) {
	var found []builtFromSource

	for i := range pins {
		p := &pins[i]
		if _, ok := p.TagCommit(); !ok {
			continue
		}

		reason, ok := reasonOf(p.Comment)
		if !ok {
			return nil, fmt.Errorf("%s pins %s at a commit, as a tool built from source is, "+
				"with no comment above it saying why: write %q and the reason", p.File, p.Symbol,
				sourceReason)
		}

		found = append(found, builtFromSource{dir: path.Dir(p.File), reason: reason})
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
