// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package marked

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/khrisrichardson/khres/modules/google/osv.dev/pkg/osv"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/advisories"
)

// A file that says a fix was not released is edited when the registry had it by then, and
// one whose pinned version locks what it does not is edited whenever that was.
func TestDiffers(t *testing.T) {
	const at = widget + "@" + first

	made := time.Date(2026, time.March, 1, 0, 0, 0, 0, time.UTC)
	fixed := vulnerable("1", osv.Npm, widget, since0(third)...)
	unfixed := vulnerable("1", osv.Npm, widget, osv.Event{Introduced: "0"},
		osv.Event{Fixed: third}.FixedBy(""))
	locks := func(version string) map[string]map[string][]string {
		return map[string]map[string][]string{at: {"locked": {version}}}
	}

	for name, c := range map[string]struct {
		had, now  Section
		published time.Time
		id, since string
	}{
		"the same": {
			had: Section{Vulnerabilities: []*osv.Vulnerability{fixed}, Locked: locks(first)},
			now: Section{Vulnerabilities: []*osv.Vulnerability{fixed}, Locked: locks(first)},
		},
		"a fix that was out": {
			had: Section{Vulnerabilities: []*osv.Vulnerability{unfixed}},
			now: Section{Vulnerabilities: []*osv.Vulnerability{fixed}}, published: made.AddDate(0, 0, -1),
			id: "1",
		},
		"a fix that came out since": {
			had: Section{Vulnerabilities: []*osv.Vulnerability{unfixed}},
			now: Section{Vulnerabilities: []*osv.Vulnerability{fixed}}, published: made.AddDate(0, 0, 1),
			id: "1", since: "a release of the package",
		},
		"a fix of a day nobody says": {
			had: Section{Vulnerabilities: []*osv.Vulnerability{unfixed}},
			now: Section{Vulnerabilities: []*osv.Vulnerability{fixed}},
			id:  "1", since: "a release of the package",
		},
		"another lock": {had: Section{Locked: locks(first)}, now: Section{Locked: locks(second)}, id: at},
		"a lock taken away": {
			had: Section{Locked: map[string]map[string][]string{at: nil}},
			now: Section{Locked: locks(second)}, id: at,
		},
		"a lock the file lacks": {
			now: Section{Locked: locks(second)}, id: at, since: "the version pinned",
		},
	} {
		o := OSV{Ecosystem: osv.Npm, Releases: func(context.Context, string) ([]Release, error) {
			return []Release{{Version: first}, {Version: third, Published: c.published}}, nil
		}}

		had, hadErr := json.Marshal(c.had)
		now, nowErr := json.Marshal(c.now)

		got, err := o.Differs(t.Context(), nil, &advisories.Comparison{
			Had: had, Now: now, Made: made, Covers: func(name string) bool { return name == widget },
		})
		if hadErr != nil || nowErr != nil || err != nil {
			t.Fatal(name, hadErr, nowErr, err)
		}

		switch {
		case c.id == "" && len(got) == 0:
		case len(got) != 1 || got[0].ID != c.id || got[0].Since != c.since:
			t.Errorf("%s: Differs = %+v; want %q since %q", name, got, c.id, c.since)
		}
	}
}
