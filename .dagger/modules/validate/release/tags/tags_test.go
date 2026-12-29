// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package tags_test

import (
	"encoding/base64"
	"slices"
	"strings"
	"testing"

	"dagger/validate/release/tags"
)

const (
	repository = "https://github.com/example/tool"
	tool       = "ghcr.io/example/tool"
	first      = "v0.2.0"
	next       = "v0.10.0"
)

// commitA and commitB are two commits.
var commitA, commitB = strings.Repeat("a", 40), strings.Repeat("b", 40)

// Previews, other names and what came before the first release are left out, and the rest
// are in the order of their versions, not of their names.
func TestReleased(t *testing.T) {
	got := tags.Released([]string{
		next, "v0.1.0", "sha256-abc", first, "v0.3.0-rc.1", "v0.0.0-20261224-abc",
		"v0.2", "latest", "0.3.0",
	}, first)
	if want := []string{first, next}; !slices.Equal(got, want) {
		t.Errorf("Released = %q, want %q", got, want)
	}
}

func TestCompare(t *testing.T) {
	image := func(version string, commits ...string) tags.Image {
		return tags.Image{Name: tool, Version: version, Commits: commits}
	}

	for name, c := range map[string]struct {
		tags      map[string]string
		images    []tags.Image
		published map[string][]string
		// want are the ref and the rule of each finding, and says is in the first.
		want []string
		says string
	}{
		"nothing": {},
		"the same": {
			tags:   map[string]string{first: commitA, next: commitB},
			images: []tags.Image{image(next, commitB), image(first, commitA), image(first, commitA)},
		},
		"built alike from two commits": {
			tags:   map[string]string{first: commitB},
			images: []tags.Image{image(first, commitA, commitB)},
		},
		"moved": {
			tags:   map[string]string{first: commitB, next: commitB},
			images: []tags.Image{image(first, commitA), image(next, commitB)},
			want:   []string{"refs/tags/v0.2.0 release-tag-moved"}, says: commitA,
		},
		"one image of two from another commit": {
			tags:   map[string]string{first: commitA},
			images: []tags.Image{image(first, commitA), image(first, commitB)},
			want:   []string{"refs/tags/v0.2.0 release-tag-moved"}, says: commitB,
		},
		"deleted": {
			images: []tags.Image{image(first, commitA), image(first, commitA)},
			want:   []string{"refs/tags/v0.2.0 release-tag-missing"}, says: "2 images",
		},
		"a tag no release made": {
			tags: map[string]string{next: commitA, first: commitA},
			want: []string{
				"refs/tags/v0.2.0 release-images-missing", "refs/tags/v0.10.0 release-images-missing",
			},
			says: commitA,
		},
		"published, and there": {
			tags:      map[string]string{first: commitA},
			images:    []tags.Image{image(first, commitA)},
			published: map[string][]string{first: {tool}},
		},
		"one of two published is gone": {
			tags:      map[string]string{first: commitA},
			images:    []tags.Image{image(first, commitA)},
			published: map[string][]string{first: {tool, tool + "-gone"}},
			want:      []string{"refs/tags/v0.2.0 release-image-missing"}, says: tool + "-gone, and",
		},
		"published, and there at another version alone": {
			tags: map[string]string{first: commitA, next: commitA},
			images: []tags.Image{
				image(next, commitA), {Name: tool + "-other", Version: first, Commits: []string{commitA}},
			},
			published: map[string][]string{first: {tool}, next: {tool}},
			want:      []string{"refs/tags/v0.2.0 release-image-missing"}, says: "release v0.2.0",
		},
		"signed by another": {
			tags: map[string]string{first: commitA},
			images: []tags.Image{
				image(first, commitA),
				{Name: tool, Version: first, Refused: tags.RuleSigner, Why: "not ours"},
			},
			want: []string{"refs/tags/v0.2.0 release-provenance-signer"}, says: tool + ":v0.2.0: not ours",
		},
		"deleted, with no provenance": {
			images: []tags.Image{{Name: tool, Version: first, Refused: tags.RuleNoProvenance}},
			want: []string{
				"refs/tags/v0.2.0 release-tag-missing", "refs/tags/v0.2.0 release-provenance-missing",
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			found := tags.Compare(c.tags, c.images, c.published)

			got := make([]string, len(found))
			for i := range found {
				got[i] = found[i].URI + " " + found[i].Rule
			}

			if !slices.Equal(got, c.want) {
				t.Fatalf("Compare = %q, want %q", got, c.want)
			}

			if len(found) > 0 && !strings.Contains(found[0].Message, c.says) {
				t.Errorf("Compare says %q, want it to say %q", found[0].Message, c.says)
			}
		})
	}
}

// envelope returns a DSSE envelope of a provenance that names the sources.
func envelope(sources string) string {
	statement := `{"predicate":{"buildDefinition":{"resolvedDependencies":[` + sources + `]}}}`

	return `{"payloadType":"application/vnd.in-toto+json","payload":"` +
		base64.StdEncoding.EncodeToString([]byte(statement)) + "\"}\n"
}

func TestCommits(t *testing.T) {
	source := func(uri, commit string) string {
		return `{"uri":"` + uri + `","digest":{"gitCommit":"` + commit + `"}}`
	}
	ours := "git+" + repository + "@refs/heads/main"

	const none = "names no commit"

	for name, c := range map[string]struct {
		envelopes string
		want      []string
		says      string
	}{
		"one": {envelopes: envelope(source(ours, commitA)), want: []string{commitA}},
		"two, one of them twice": {
			envelopes: envelope(source(ours, commitB)) + "\n" + envelope(source(ours, commitA)) +
				envelope(source(ours, commitB)),
			want: []string{commitA, commitB},
		},
		"beside another source": {
			envelopes: envelope(source("https://example.com/x", commitB) + "," + source(ours, commitA)),
			want:      []string{commitA},
		},
		"another repository": {
			envelopes: envelope(source("git+"+repository+"-fork@refs/heads/main", commitA)), says: "-fork",
		},
		"one of two of another repository": {
			envelopes: envelope(source(ours, commitA)) +
				envelope(source("git+https://example.com/x@v1", commitA)),
			says: "example.com/x",
		},
		"no commit": {envelopes: envelope(`{"uri":"` + ours + `"}`), says: none},
		"a part of a commit": {
			envelopes: envelope(source(ours, commitA[:12])), says: none,
		},
		"none":                   {envelopes: "\n", says: "no provenance"},
		"no envelope":            {envelopes: "not json\n", says: "envelope"},
		"an envelope of nothing": {envelopes: `{"payload":""}`, says: "read a provenance"},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := tags.Commits(c.envelopes, repository)
			if !slices.Equal(got, c.want) || (err == nil) != (c.says == "") ||
				err != nil && !strings.Contains(err.Error(), c.says) {
				t.Errorf("Commits = %q, %v; want %q, saying %q", got, err, c.want, c.says)
			}
		})
	}
}
