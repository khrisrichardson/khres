// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// decisionsDir holds the decision records, one numbered file each.
const decisionsDir = "docs/decisions"

// decisionTitle matches a decision record's heading: its number and title.
var decisionTitle = regexp.MustCompile(`(?m)^# (\d+)\. (.+)$`)

// decisionsList returns a Markdown list of the decision records, each linked
// from a README in dir, with the number and title its heading gives. It is a
// bullet list, so each record keeps its own number wherever it is listed.
func (t *tables) decisionsList(ctx context.Context, dir string) (string, error) {
	files, err := t.source.Directory(decisionsDir).Glob(ctx, "[0-9]*.md")
	if err != nil {
		return "", err
	}

	slices.Sort(files)

	var b strings.Builder

	for _, f := range files {
		file := path.Join(decisionsDir, f)

		contents, err := t.source.File(file).Contents(ctx)
		if err != nil {
			return "", err
		}

		m := decisionTitle.FindStringSubmatch(contents)
		if m == nil {
			return "", fmt.Errorf("%s has no heading such as # 1. Title", file)
		}

		rel, err := filepath.Rel(dir, file)
		if err != nil {
			return "", err
		}

		fmt.Fprintf(&b, "- [%s. %s](%s)\n", m[1], m[2], filepath.ToSlash(rel))
	}

	return b.String(), nil
}
