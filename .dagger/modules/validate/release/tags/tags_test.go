// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package tags_test

import (
	"encoding/base64"
	"slices"
	"strings"
	"testing"
	"time"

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

// Each case changes one release in which nothing is wrong.
func TestCompare(t *testing.T) {
	const moved, missing = "release-tag-moved", "release-tag-missing"

	image := func(name string, commits ...string) tags.Image {
		return tags.Image{Name: name, Version: first, Commits: commits}
	}

	for name, c := range map[string]struct {
		change func(r *tags.Release)
		// want are the rules of the findings, and says is in the first.
		want []string
		says string
	}{
		"nothing wrong": {change: func(*tags.Release) {}},
		"no image":      {change: func(r *tags.Release) { r.Images, r.Published = nil, nil }},
		"no archive yet": {
			change: func(r *tags.Release) { r.Archive = nil },
		},
		"built alike from two commits": {
			change: func(r *tags.Release) { r.Images[0].Commits = []string{commitB, commitA} },
		},
		"an image that the release says nothing of": {
			change: func(r *tags.Release) { r.Published = nil },
		},
		"moved": {
			change: func(r *tags.Release) { r.Commit, r.Stated = commitB, false },
			want:   []string{"release-statement-missing", moved, moved}, says: commitB,
		},
		"no statement": {
			change: func(r *tags.Release) { r.Stated = false },
			want:   []string{"release-statement-missing"}, says: commitA,
		},
		"an archive of another commit": {
			change: func(r *tags.Release) { r.Archive.Commit = commitB },
			want:   []string{moved}, says: "source says " + commitB,
		},
		"an image of another commit": {
			change: func(r *tags.Release) { r.Images = append(r.Images, image(tool, commitB)) },
			want:   []string{moved}, says: tool + " says it was built from " + commitB,
		},
		"a deleted tag": {
			change: func(r *tags.Release) { r.Commit, r.Stated = "", false },
			want:   []string{missing}, says: "release v0.2.0 has no Git tag",
		},
		"a deleted tag and release": {
			change: func(r *tags.Release) {
				*r = tags.Release{Version: first, Images: []tags.Image{image(tool, commitA)}}
			},
			want: []string{missing}, says: "1 images have version v0.2.0, as " + tool,
		},
		"a tag no release has": {
			change: func(r *tags.Release) { *r = tags.Release{Version: first, Commit: commitA} },
			want:   []string{"release-missing"}, says: commitA,
		},
		"a refused archive": {
			change: func(r *tags.Release) {
				r.Archive = &tags.Archive{Refused: tags.RuleContent, Why: "not alike"}
			},
			want: []string{"release-archive-content"}, says: "release v0.2.0: not alike",
		},
		"one of two published images is gone": {
			change: func(r *tags.Release) { r.Published = append(r.Published, tool+"-gone") },
			want:   []string{"release-image-missing"}, says: tool + "-gone, and",
		},
		"an image signed by another": {
			change: func(r *tags.Release) {
				r.Images[0] = tags.Image{Name: tool, Refused: tags.RuleSigner, Why: "not ours"}
			},
			want: []string{"release-provenance-signer"}, says: tool + ":v0.2.0: not ours",
		},
		"a deleted tag, and an image with no provenance": {
			change: func(r *tags.Release) {
				r.Commit, r.Images[0].Refused = "", tags.RuleNoProvenance
			},
			want: []string{missing, "release-provenance-missing"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := tags.Release{
				Version: first, Commit: commitA, Made: true, Stated: true,
				Archive: &tags.Archive{Commit: commitA},
				Images:  []tags.Image{image(tool, commitA)}, Published: []string{tool},
			}
			c.change(&r)

			// The other release has nothing wrong, and is not named.
			found := tags.Compare([]tags.Release{
				{Version: next, Commit: commitB, Made: true, Stated: true}, r,
			})

			got := make([]string, len(found))
			for i := range found {
				got[i] = found[i].Rule

				if found[i].URI != "refs/tags/v0.2.0" {
					t.Errorf("%s is at %s, want the tag in full", found[i].Rule, found[i].URI)
				}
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

func TestUnderway(t *testing.T) {
	now := time.Date(2026, time.December, 30, 12, 0, 0, 0, time.UTC)

	for name, c := range map[string]struct {
		commit string
		made   bool
		// ago are how long before now each image was signed.
		ago  []time.Duration
		want bool
	}{
		"its images alone":      {ago: []time.Duration{time.Hour}, want: true},
		"the last of them":      {ago: []time.Duration{3 * time.Hour, time.Hour}, want: true},
		"its tag, no release":   {commit: commitA, ago: []time.Duration{time.Hour}, want: true},
		"a release, no tag":     {made: true, ago: []time.Duration{time.Hour}, want: true},
		"signed two hours ago":  {ago: []time.Duration{2 * time.Hour}},
		"a release and its tag": {commit: commitA, made: true, ago: []time.Duration{time.Hour}},
		"no image":              {commit: commitA},
	} {
		t.Run(name, func(t *testing.T) {
			r := tags.Release{Version: first, Commit: c.commit, Made: c.made}
			for _, ago := range c.ago {
				r.Images = append(r.Images, tags.Image{Signed: now.Add(-ago)})
			}

			if got := r.Underway(now); got != c.want {
				t.Errorf("Underway = %t, want %t", got, c.want)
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
