// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package declaration

import (
	"regexp"
	"strings"
	"testing"
)

// FuzzRegions checks that a line added inside a region changes that region's
// content and nothing of the text around it, which is what lets a generator
// own a region of a file another owns the rest of.
func FuzzRegions(f *testing.F) {
	for _, contents := range []string{
		"# m\n\nProse.\n\n<!-- BEGIN t -->\n| a |\n<!-- END t -->\n",
		"<!-- BEGIN one -->\n1\n<!-- END one -->\ntext\n<!-- BEGIN two -->\n<!-- END two -->\n",
	} {
		f.Add(contents, "| b |")
	}

	f.Fuzz(func(t *testing.T, contents, line string) {
		addToRegion(t, Regions(), marker, contents, line)
	})
}

// FuzzLineCommentRegions checks that a line added inside a region marked by
// line comments changes that region's content and nothing of the text around
// it, as FuzzRegions checks of one marked by HTML comments.
func FuzzLineCommentRegions(f *testing.F) {
	for _, contents := range []string{
		"# a comment\n/x attr\n# BEGIN g\n/y attr\n# END g\n",
		"<!-- BEGIN t -->\n# BEGIN one\n1\n# END one\ntext\n# BEGIN two\n# END two\n",
	} {
		f.Add(contents, "/z attr")
	}

	lineMarker := regexp.MustCompile(`^# (BEGIN|END) (\S+)$`)

	f.Fuzz(func(t *testing.T, contents, line string) {
		addToRegion(t, LineCommentRegions("#"), lineMarker, contents, line)
	})
}

// addToRegion adds line after the first BEGIN marker of contents that m
// matches, and fails unless part's mask then finds line added to that
// region's content and the text around it as it was.
func addToRegion(t *testing.T, part Part, m *regexp.Regexp, contents, line string) {
	t.Helper()

	masked, err := part.Mask(contents)
	if err != nil || len(masked.Values) == 0 ||
		strings.Contains(line, "\n") || m.MatchString(line) {
		return
	}

	// The first BEGIN marker opens the first region the mask finds.
	var b strings.Builder

	added := false

	for l := range strings.Lines(contents) {
		b.WriteString(l)

		sub := m.FindStringSubmatch(strings.TrimRight(l, "\n"))
		if !added && len(sub) == 3 && sub[1] == "BEGIN" {
			b.WriteString(line + "\n")

			added = true
		}
	}

	again, err := part.Mask(b.String())
	if err != nil {
		t.Fatalf("Mask(%q) = %v after adding %q to a region", b.String(), err, line)
	}

	if again.Text != masked.Text {
		t.Errorf("adding %q to a region of %q changed the text around it", line, contents)
	}

	if want := line + "\n" + masked.Values[0].Content; again.Values[0].Content != want {
		t.Errorf("region %s = %q after adding %q, want %q",
			masked.Values[0].Name, again.Values[0].Content, line, want)
	}
}
