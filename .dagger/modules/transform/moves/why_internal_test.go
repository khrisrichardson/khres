// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package moves

import (
	"slices"
	"strings"
	"testing"
)

const (
	whyGit     = "https://github.com/actions/checkout.git"
	whyImage   = "ghcr.io/org/image"
	whyApk     = "https://packages.wolfi.dev/os?name=zstd"
	whyStill   = "https://example.invalid/still"
	whyUndated = "https://example.invalid/undated"
	whyPolicy  = "https://example.invalid/policy"
	whyHeld    = "https://example.invalid/held"
	whyGone    = "https://example.invalid/gone"
	whyApkAt   = "1.5.0-r0"
	whyNewest  = "newest"
	whyWas     = "1.0.0"
	whyBeyond  = "2.0.0, the newest"
)

// A record goes to each source that moved, by its first setter, and to each that
// held; a move hold took back reads as held by its signature rule, not as the
// engine's move; a source whose pins did not move, or that reported no reason,
// gets none.
func TestRecordsOf(t *testing.T) {
	commit, next := strings.Repeat("a", 40), strings.Repeat("b", 40)
	was := map[string]string{
		whyGit + "?ref/hash/string":   commit,
		whyImage + "?name:tag@digest": whyImage + ":v1@sha256:1",
		whyImage + "@digest":          "sha256:1",
		whyApk:                        whyApkAt,
		whyStill:                      whyWas,
		whyUndated:                    whyWas,
		whyPolicy:                     whyWas,
		whyGone:                       whyWas,
		whyHeld:                       "v1.8.0@sha256:x",
	}
	now := map[string]string{
		whyGit + "?ref/hash/string":   next,
		whyImage + "?name:tag@digest": whyImage + ":v2@sha256:2",
		whyImage + "@digest":          "sha256:2",
		whyApk:                        whyApkAt,
		whyStill:                      whyWas,
		whyUndated:                    whyWas,
		whyPolicy:                     whyWas,
		whyGone:                       whyWas,
		whyHeld:                       "v1.9.0@sha256:y",
	}
	results := []Result{
		{Source: whyGit, Reason: "floor", Detail: "v8.0.0, the newest, was published 2026-12-11"},
		{Source: whyImage, Reason: whyNewest},
		{Source: whyApk, Reason: reasonHeldFloor, Detail: "1.6.0-r0, the newest"},
		{Source: whyStill, Reason: whyNewest},
		{Source: whyUndated, Reason: reasonHeldUndated, Detail: whyBeyond},
		{Source: whyPolicy, Reason: reasonHeldPolicy, Detail: whyBeyond},
		{Source: whyGone, Reason: reasonHeldAllWithdrawn, Detail: foundGone},
		{Source: whyHeld, Reason: whyNewest},
		{Source: "https://example.invalid/none"},
	}
	held := []heldPin{{
		Setter: whyHeld, At: "v1.8.0@sha256:x", Rejected: "v1.9.0@sha256:y",
		Reason: "no signature",
	}}
	want := []Record{
		{
			Source: whyHeld, From: "v1.8.0", To: "v1.9.0",
			Reason: reasonHeldSignature, Detail: "no signature",
		},
		{
			Source: whyGit, From: "aaaaaaa", To: "bbbbbbb", Reason: "floor",
			Detail: "v8.0.0, the newest, was published 2026-12-11",
		},
		{Source: whyImage, From: "v1", To: "v2", Reason: whyNewest},
		{Source: whyApk, From: whyApkAt, Reason: reasonHeldFloor, Detail: "1.6.0-r0, the newest"},
		{Source: whyUndated, From: whyWas, Reason: reasonHeldUndated, Detail: whyBeyond},
		{Source: whyGone, From: whyWas, Reason: reasonHeldAllWithdrawn, Detail: foundGone},
		{Source: whyPolicy, From: whyWas, Reason: reasonHeldPolicy, Detail: whyBeyond},
	}
	got := recordsOf(results, held, was, now)

	slices.SortFunc(want, func(a, b Record) int { return strings.Compare(a.Source, b.Source) })

	if !slices.Equal(got, want) {
		t.Errorf("recordsOf =\n%+v\nwant\n%+v", got, want)
	}
}

// A record's line is read back once, however many reconciles printed it, and a
// line that only mentions the prefix, as the log's echo of a file may, is none.
func TestParseRecords(t *testing.T) {
	log := `12:00:01 [transform/pins] | pin {"source":"a","from":"1","to":"2","reason":"newest"}
12:00:02 [file] |     re := "] | pin {"
12:05:01 [transform/pins] | pin {"source":"a","from":"1","to":"2","reason":"newest"}
12:05:02 [transform/pins] | pin {"source":"b","from":"1","reason":"held-floor"}
`
	got, err := ParseRecords(log)

	want := []Record{
		{Source: "a", From: "1", To: "2", Reason: whyNewest},
		{Source: "b", From: "1", Reason: reasonHeldFloor},
	}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("ParseRecords = %+v, %v, want %+v", got, err, want)
	}

	if _, err := ParseRecords("x] | pin {not json}\n"); err == nil {
		t.Error("ParseRecords of a broken record succeeded")
	}
}

// The tables come in the order of reasonSections, a reason none of them names
// last, and a held pin has no release it moved to.
func TestRenderRecords(t *testing.T) {
	got := RenderRecords([]Record{
		{Source: "a", From: "1", To: "2", Reason: whyNewest},
		{Source: "b", From: "1", Reason: reasonHeldFloor, Detail: "2, the newest | young"},
		{Source: "c", From: "1", To: "3", Reason: "vulnerability", Detail: "1 has GO-1"},
		{Source: "d", From: "1", To: "2", Reason: "other"},
		{Source: "e", From: "1", Reason: reasonHeldUndated},
		{Source: "f", From: "1", Reason: reasonHeldPolicy},
		{Source: "g", From: "1", Reason: reasonHeldAllWithdrawn, Detail: "`@b` | [c](d)"},
	})
	order := []string{
		"to fix a known vulnerability", "withdrew every release", "younger than the release-age floor",
		"no known date", "outside its update policy", "Moved to the newest release**", "**other**",
	}
	at := -1

	for _, s := range order {
		i := strings.Index(got, s)
		if i <= at {
			t.Fatalf("RenderRecords: %q out of order in\n%s", s, got)
		}

		at = i
	}

	if !strings.Contains(got, "| `b` | `1` | – | 2, the newest \\| young |") {
		t.Errorf("RenderRecords: held row wrong in\n%s", got)
	}

	if !strings.Contains(got, "| `g` | `1` | – | `'@b' \\| [c](d)` |") {
		t.Errorf("RenderRecords: a publisher's message is not in a code span in\n%s", got)
	}

	if RenderRecords(nil) != "" {
		t.Error("RenderRecords(nil) is not empty")
	}
}

func TestShown(t *testing.T) {
	for in, want := range map[string]string{
		strings.Repeat("c", 40):             "ccccccc",
		"v1.2.3@sha256:abc":                 "v1.2.3",
		"ghcr.io/org/image:v1.2.3@sha256:a": "v1.2.3",
		"registry:5000/org/image@sha256:a":  "registry:5000/org/image",
		"1.6.0-r0":                          "1.6.0-r0",
	} {
		if got := shown(in); got != want {
			t.Errorf("shown(%q) = %q, want %q", in, got, want)
		}
	}
}
