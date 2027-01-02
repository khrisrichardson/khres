// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package osv

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"slices"
	"strings"
	"testing"
	"time"
)

// Every way to change a copy of a record is found, and so is a record of nobody's, while a
// copy that was right when it was made is not said to be wrong.
func TestDifferences(t *testing.T) {
	const (
		id     = "GO-2026-0001"
		before = "2026-12-01T00:00:00Z"
		after  = "2026-12-20T00:00:00Z"

		missing = "is missing"

		// Releases: one from before the fix, one withdrawn, two that were out when the copy was
		// made, and afterFix, which came since.
		older, yanked, good, better = "0.50.0", "0.62.0", "0.64.0", "0.65.0"
	)

	record := func(modified string, ranges ...Range) *Vulnerability {
		v := vuln(id, xnet, ranges...)
		v.Modified = modified

		return v
	}
	moved := func(release string) *Vulnerability {
		v := record(before, semverRange("+0", "-"+netFix))
		v.Affected[0].Ranges[0].Events[1] = v.Affected[0].Ranges[0].Events[1].FixedBy(release)

		return v
	}
	withdrawn := func(at string) *Vulnerability {
		v := record(before, semverRange("+0", "-"+netFix))
		v.Withdrawn = at

		return v
	}
	other := func(modified string) *Vulnerability {
		v := vuln("GO-2026-0002", "golang.org/x/other", semverRange("+0"))
		v.Modified = modified

		return v
	}
	aliased := record(before, semverRange("+0", "-"+netFix))
	aliased.Aliases = []string{"GO-2026-0002"}

	named := record(before, semverRange("+0", "-"+netFix))
	named.Affected[0].Versions = []string{"0.70.0"}

	right := record(before, semverRange("+0", "-"+netFix))
	elsewhere := vuln(id, "golang.org/x/other", semverRange("+0"))
	elsewhere.Modified = before

	for name, tt := range map[string]struct {
		// had is the copy's record, known osv.dev's in the new answer, and raw its record by ID.
		had, known, raw *Vulnerability
		says, since     string
	}{
		"the same": {had: right, known: right},
		"deleted":  {known: right, says: missing},
		"a fix lowered": {
			had: record(before, semverRange("+0", "-0.50.0")), known: right, says: "<0.50.0",
		},
		"a start raised": {
			had: record(before, semverRange("+0.61.5", "-"+netFix)), known: right, says: ">=0.61.5",
		},
		"a fix taken away": {
			had: record(before, semverRange("+0")), known: right, says: "osv.dev says >=0,<" + netFix,
		},
		"its package taken away":   {had: record(before), known: right, says: "says nothing"},
		"a version it names taken": {had: right, known: named, says: "=0.70.0"},
		"made up":                  {had: right, says: "is no record"},
		"made up of another package": {
			had: right, raw: elsewhere, says: "names " + xnet,
		},
		"withdrawn since":   {had: right, raw: withdrawn(after), says: "withdrew", since: after},
		"withdrawn by then": {had: right, raw: withdrawn(before), says: "withdrew"},
		"withdrawn since, and edited": {
			had: record(before, semverRange("+0", "-9.9.9")), raw: withdrawn(after), says: "<9.9.9",
		},
		"replaced since": {
			had: right, raw: aliased, known: other(after), says: "whose place GO-2026-0002 has",
			since: after,
		},
		"replaced by then": {
			had: right, raw: aliased, known: other(before), says: "whose place GO-2026-0002 has",
		},
		"replaced since, and moved to no release": {
			had: moved("0.99.0"), raw: aliased, known: other(after), says: "which is no release",
		},
		"of nothing's": {had: right, raw: right, says: "does not list", since: unknownTime},
		"changed since": {
			had: record(before, semverRange("+0")), known: record(after, semverRange("+0", "-"+netFix)),
			says: "osv.dev says", since: after,
		},
		"published since": {
			known: record(after, semverRange("+0")), says: missing, since: after,
		},
		"of an unknown time": {
			known: record("", semverRange("+0")), says: missing, since: unknownTime,
		},
		"moved to a release": {had: moved(afterFix), known: moved(afterFix)},
		"moved to no release": {
			had: moved("0.99.0"), known: moved(afterFix), says: "to 0.99.0, which is no release",
		},
		"moved below the fix": {
			had: moved(older), known: moved(afterFix), says: "to " + older + ", which is below it",
		},
		"moved past the release there was": {
			had: moved(better), known: moved(good), says: "to " + better,
		},
		"moved past one that came since": {
			had: moved(good), known: moved(afterFix), says: "to " + good, since: anyRelease,
		},
		"moved to one that was withdrawn": {
			had: moved(yanked), known: moved(better), says: "to " + yanked, since: anyRelease,
		},
		"moved to one in good standing, below": {
			had: moved(good), known: moved(better), says: "to " + good,
		},
		"moved to none, and one was out": {had: moved(""), known: moved(good), says: "to no release"},
		"moved to none, and one came since": {
			had: moved(""), known: moved(afterFix), says: "to no release", since: anyRelease,
		},
		"of a package it doesn't have": {known: elsewhere},
	} {
		t.Run(name, func(t *testing.T) {
			client := &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
				if tt.raw == nil || path.Base(r.URL.Path) != id {
					return &http.Response{StatusCode: http.StatusNotFound, Body: http.NoBody}, nil
				}

				body, err := json.Marshal(tt.raw)
				if err != nil {
					return nil, fmt.Errorf("write the record: %w", err)
				}

				return &http.Response{
					StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(string(body))),
				}, nil
			})}

			records := func(v *Vulnerability) []*Vulnerability {
				if v == nil {
					return nil
				}

				return []*Vulnerability{v}
			}

			c := &Copy{
				Records: records(tt.had), Ecosystem: Go, Covers: func(name string) bool { return name == xnet },
				Made: time.Date(2026, time.December, 10, 0, 0, 0, 0, time.UTC),
				Release: func(_ context.Context, _, version string) (Release, error) {
					at, out := map[string]string{
						older: "2026-01-01", yanked: "2026-01-02", good: "2026-01-04", better: "2026-01-05",
						afterFix: "2026-12-15",
					}[version]
					day, _ := time.Parse(time.DateOnly, at)

					return Release{Out: out, Withdrawn: version == yanked, At: day}, nil
				},
			}

			got, err := c.Differences(t.Context(), client, records(tt.known))
			if err != nil {
				t.Fatal(err)
			}

			if tt.says == "" {
				if len(got) != 0 {
					t.Errorf("it differs: %+v", got)
				}

				return
			}

			if len(got) != 1 || got[0].ID != id || !strings.Contains(got[0].Says, tt.says) ||
				got[0].Since != tt.since {
				t.Errorf("Differences = %+v; want one that says %q, since %q", got, tt.says, tt.since)
			}
		})
	}
}

// A record that can't be read is an error, not a difference, and those found are in the order
// of their IDs.
func TestDifferencesFails(t *testing.T) {
	client := &http.Client{Transport: roundTrip(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusBadGateway, Status: "502", Body: http.NoBody}, nil
	})}
	c := &Copy{
		Records:   []*Vulnerability{vuln("a", xnet, semverRange("+0"))},
		Ecosystem: Go, Covers: func(string) bool { return true },
	}

	if got, err := c.Differences(t.Context(), client, nil); err == nil {
		t.Errorf("Differences = %+v; want an error", got)
	}

	c.Records = nil

	got, err := c.Differences(t.Context(), client, []*Vulnerability{
		vuln("c", xnet, semverRange("+0")), vuln("b", xnet, semverRange("+0")),
	})
	if err != nil || !slices.IsSortedFunc(got, func(a, b Difference) int {
		return strings.Compare(a.ID, b.ID)
	}) || len(got) != 2 {
		t.Errorf("Differences = %+v, %v; want two, sorted", got, err)
	}
}

// A copy that a reader takes otherwise than osv.dev's record is found, however it is written,
// both when osv.dev still lists the record and when it is only read again.
func TestDifferencesReading(t *testing.T) {
	const (
		record = `{"id":"GO-1","modified":"2026-01-01T00:00:00Z","affected":[`
		goes   = `{"package":{"ecosystem":"Go","name":"example.com/w"},"ranges":[`
		range0 = `{"type":"SEMVER","events":[{"introduced":"0"}`
		fixed  = record + goes + range0 + `,{"fixed":"1.2.0"}]}]}]}`
		open   = record + goes + range0 + `]}]}]}`
		git    = `{"type":"GIT","events":[{"introduced":"0"},{"fixed":"9.9.9"}]}`
	)

	for name, tt := range map[string]struct {
		had, now string
		// same is whether they say the same, and samePlain whether a record that was read again
		// does. That one may have what no copy keeps.
		same, samePlain bool
	}{
		"the same": {had: fixed, now: fixed, same: true, samePlain: true},
		"twice, the first edited": {
			had: record + goes + range0 + `,{"fixed":"9.9.9"}]}]}]},` + fixed, now: fixed,
		},
		"a fix beside the last affected": {
			had: record + goes + range0 + `,{"last_affected":"1.1.0","fixed":"0.5.0"}]}]}]}`,
			now: record + goes + range0 + `,{"last_affected":"1.1.0"}]}]}]}`,
		},
		"a fix beside the start": {
			had: record + goes + `{"type":"SEMVER","events":[{"introduced":"0","fixed":"9.9.9"}]}]}]}`,
			now: open,
		},
		"a range of commits added": {
			had: record + goes + range0 + `]},` + git + `]}]}`, now: open,
		},
		"a range of commits left out": {
			had: open, now: record + goes + range0 + `]},` + git + `]}]}`, samePlain: true,
		},
		"one fix in two ranges, the first moved": {
			had: record + goes + range0 + `,{"fixed":"9.9.9","ends":"1.2.0"}]},` + range0 +
				`,{"fixed":"1.2.0"}]}]}]}`,
			now: record + goes + range0 + `,{"fixed":"1.2.0"}]},` + range0 + `,{"fixed":"1.2.0"}]}]}]}`,
		},
		"ranges in another order": {
			had: record + goes + range0 + `]},` + range0 + `,{"fixed":"1.2.0"}]}]}]}`,
			now: record + goes + range0 + `,{"fixed":"1.2.0"}]},` + range0 + `]}]}]}`,
		},
		"an alias that hides it": {
			had: strings.Replace(fixed, `"affected"`, `"aliases":["GO-2"],"affected"`, 1), now: fixed,
		},
		"what it says of another ecosystem": {
			had: fixed, same: true, samePlain: true,
			now: strings.Replace(fixed, goes, `{"package":{"ecosystem":"npm","name":"example.com/w"},`+
				`"versions":["1.0.0"]},`+goes, 1),
		},
		"versions within its ranges": {
			had: fixed, samePlain: true,
			now: strings.Replace(fixed, `"ranges"`, `"versions":["1.0.0"],"ranges"`, 1),
		},
	} {
		for _, listed := range []bool{true, false} {
			t.Run(name+map[bool]string{true: ", listed", false: ", read again"}[listed], func(t *testing.T) {
				var had, now []*Vulnerability

				if err := errors.Join(
					json.Unmarshal([]byte("["+tt.had+"]"), &had), json.Unmarshal([]byte("["+tt.now+"]"), &now),
				); err != nil {
					t.Fatal(err)
				}

				client := &http.Client{Transport: roundTrip(func(*http.Request) (*http.Response, error) {
					return &http.Response{
						StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(tt.now)),
					}, nil
				})}
				same := tt.same

				if !listed {
					now, same = nil, tt.samePlain
				}

				got, err := (&Copy{
					Records: had, Ecosystem: Go, Covers: func(string) bool { return true },
					Made: time.Date(2026, time.June, 1, 0, 0, 0, 0, time.UTC),
					Release: func(_ context.Context, _, version string) (Release, error) {
						return Release{Out: version != "9.9.9"}, nil
					},
				}).Differences(t.Context(), client, now)
				if err != nil {
					t.Fatal(err)
				}

				// A record that osv.dev doesn't list is a difference that something may excuse.
				found := slices.ContainsFunc(got, func(d Difference) bool { return d.Since == "" })
				if found == same {
					t.Errorf("Differences = %+v; want one: %t", got, !same)
				}
			})
		}
	}

	if _, err := (&Copy{Records: []*Vulnerability{nil}}).Differences(
		t.Context(), &http.Client{}, nil); err == nil {
		t.Error("a record that says nothing passed")
	}
}

// The fix of a range of commits is never a version to move to, whatever a copy says of it.
func TestFixOfCommits(t *testing.T) {
	v := vuln("GO-1", xnet, Range{Type: "SEMVER", Events: []Event{
		{Introduced: "0"}, {LastAffected: "1.1.0"},
	}}, Range{Type: "GIT", Events: []Event{{Introduced: "0"}, {Fixed: "9.9.9", Ends: "abc123"}}})
	p := Package{Ecosystem: Go, Name: xnet, Version: "v1.0.0"}

	if fix, ok := Fix(p, []*Vulnerability{v}); ok {
		t.Errorf("Fix = %q; want none", fix)
	}

	if got := Fixed(p, []*Vulnerability{v}); len(got) != 1 {
		t.Errorf("Fixed = %v; want the one that affects it", got)
	}
}

// A release whose builds alone differ went neither up nor down, so what may have changed it is
// the one there is now.
func TestMoved_Build(t *testing.T) {
	made := time.Date(2026, time.March, 1, 0, 0, 0, 0, time.UTC)
	c := &Copy{Made: made, Release: func(_ context.Context, _, version string) (Release, error) {
		return Release{Out: true, At: made.AddDate(0, 0, len(version)-len("v1.0.0+a")-1)}, nil
	}}

	for now, want := range map[string]bool{"v1.0.0+bb": true, "v1.0.0+b": false} {
		moved, err := c.moved(t.Context(), move{name: xnet, had: "v1.0.0+a", now: now})
		if err != nil || moved != want {
			t.Errorf("moved to %s = %t, %v; want %t", now, moved, err, want)
		}
	}
}
