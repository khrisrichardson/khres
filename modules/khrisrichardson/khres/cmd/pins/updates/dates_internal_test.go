// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package updates

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	pinsreport "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/report"
)

// A pin that waits only for want of a date moves once what it waits for is old enough, and
// a branch's to an older commit when the newest is not.
// A tag is as old as its commit. Whatever else a pin waits for, its
// date changes nothing.
func TestTakeDates(t *testing.T) {
	const (
		was, middle, head = "aaaa", "bbbb", "cccc"

		newest, address = "https://example.com/latest/x.zip", "https://github.com/o/r"
		tagAddress      = "https://git.example/o/r"
		noDate, noHost  = "no date", "the host is down"

		// tooLate is the first second after the cutoff.
		tooLate = "2026-12-20T00:00:01Z"
	)

	cutoff := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	early, late := cutoff.Add(-time.Hour), cutoff.Add(time.Second)
	branch := marker.Pin{Purl: "pkg:github/o/r#part", Version: "main", Digest: was}
	archive := marker.Pin{
		Purl: "pkg:generic/x.zip?download_url=" + newest, Version: "2.0.0", Digest: was,
		Algorithm: "sha256",
	}

	tag := marker.Pin{Purl: "pkg:generic/r?vcs_url=git+" + tagAddress, Version: "0.4.0", Digest: was}

	waits := func(pin marker.Pin, version, digest string) pinsreport.Found {
		to := pin
		to.Version, to.Digest = version, digest

		return pinsreport.Found{
			Pin: pin, State: pinsreport.Held, To: to, Young: []marker.Pin{to}, Undated: true, Why: noDate,
		}
	}
	of := map[string]pinsreport.Found{
		"branch": waits(branch, "main", head), "archive": waits(archive, "2.0.1", ""),
		"tag": waits(tag, "0.4.1", head),
	}
	old := waits(branch, "main", head)
	old.Undated = false

	for name, c := range map[string]struct {
		found  pinsreport.Found
		commit string
		when   time.Time
		err    error

		state             pinsreport.State
		to, newer, reason string
	}{
		"a new archive": {
			found: of["archive"], when: late, state: pinsreport.Held, reason: tooLate,
		},
		"an archive at the cutoff": {found: of["archive"], when: cutoff, state: pinsreport.Moves},
		"an archive with no date":  {found: of["archive"], state: pinsreport.Held, reason: noDate},
		"an archive dated 1970": {
			found: of["archive"], when: time.Unix(0, 0), state: pinsreport.Held, reason: noDate,
		},
		"an archive nobody can date": {found: of["archive"], err: errors.New(noHost), reason: noHost},
		"a branch at its head": {
			found: of["branch"], commit: head, when: early, state: pinsreport.Moves, to: head,
		},
		"a branch behind its head": {
			found: of["branch"], commit: middle, when: early, state: pinsreport.Moves, to: middle,
			newer: head,
		},
		"a branch of new commits": {
			found: of["branch"], when: late, state: pinsreport.Held, to: head,
			reason: tooLate,
		},
		"a branch nobody can read": {found: of["branch"], err: errors.New(noHost), reason: noHost},
		"an old tag":               {found: of["tag"], when: early, state: pinsreport.Moves, to: head},
		"a new tag": {
			found: of["tag"], when: late, state: pinsreport.Held, to: head,
			reason: tooLate,
		},
		"a tag nobody can read": {found: of["tag"], err: errors.New(noHost), reason: noHost},
		"one that waits for more": {
			found: old, when: early, state: pinsreport.Held, to: head, reason: noDate,
		},
	} {
		found := []pinsreport.Found{c.found}
		TakeDates(t.Context(), found, func(*marker.Pin) time.Time { return cutoff }, Dates{
			Branch: func(_ context.Context, url, offered, pinned string, by time.Time) (
				string, time.Time, error,
			) {
				if want := []string{address, head, was}; !by.Equal(cutoff) ||
					!slices.Equal([]string{url, offered, pinned}, want) {
					t.Errorf("%s: asked of %s, %s to %s by %s", name, url, pinned, offered, by)
				}

				return c.commit, c.when, c.err
			},
			Tag: func(_ context.Context, url, tagged string) (time.Time, error) {
				if url != tagAddress || tagged != "0.4.1" {
					t.Errorf("%s: asked of tag %s of %s", name, tagged, url)
				}

				return c.when, c.err
			},
			Archive: func(_ context.Context, url, version string) (time.Time, error) {
				if url != newest || version != "2.0.1" {
					t.Errorf("%s: asked of %s at %s", name, url, version)
				}

				return c.when, c.err
			},
		})

		published := ""
		if c.found.Undated && c.when.Unix() > 0 {
			published = c.when.Format(time.RFC3339)
		}

		got := []string{found[0].To.Digest, found[0].Newer, found[0].Published}
		if want := []string{c.to, c.newer, published}; found[0].State != c.state ||
			!slices.Equal(got, want) {
			t.Errorf("%s: %+v; want state %d, and %q", name, found[0], c.state, want)
		}

		requireWhy(t, name, &found[0], c.reason)
	}
}

// requireWhy fails unless f, of the case name, says reason, and nothing without one, and
// names what it waits for while it waits.
func requireWhy(t *testing.T, name string, f *pinsreport.Found, reason string) {
	t.Helper()

	if !strings.Contains(f.Why, reason) || (reason == "") != (f.Why == "") {
		t.Errorf("%s: says %q, want %q", name, f.Why, reason)
	}

	if held := f.State == pinsreport.Held; held != (len(f.Young) > 0) {
		t.Errorf("%s: waits for %+v; want any: %v", name, f.Young, held)
	}
}
