// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"dagger.io/dagger/core"

	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome/control"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/advisories"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/hosts"

	"dagger/pins/floors"
)

// advisoriesEditedCheck is the coordinate of AdvisoriesEdited, as control.Control's Check
// names it.
const advisoriesEditedCheck = "dag://#Pins.advisoriesEdited"

// plantedID is the vulnerability of the planted widget, which its version 1.2.0 fixes.
const plantedID = "GO-0000-0001"

// plantedWidgets are the files of a workspace that requires widget below its fix.
var plantedWidgets = map[string]string{
	plantedMod: "module example.com/a\n\ngo 1.27\n\nrequire example.com/widget v1.0.0\n",
}

// plantedSource answers as osv.dev, Wolfi and a module proxy do about widget, whose vulnerability
// osv.dev last changed at modified, and answers 404 to anything else.
type plantedSource struct{ modified time.Time }

// RoundTrip answers r.
func (s plantedSource) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Body != nil {
		if err := r.Body.Close(); err != nil {
			return nil, fmt.Errorf("close the query: %w", err)
		}
	}

	const proxied = hosts.GoProxy + "/example.com/widget/@v/"

	answers := map[string]string{
		// Wolfi's database is read for a workspace that pins none of its packages too.
		hosts.Wolfi + "/os/security.json": `{"packages": [{"pkg": {"name": "git"}}]}`,

		hosts.OSV + "/v1/querybatch": `{"results": [{"vulns": [{"id": "` + plantedID + `"}]}]}`,
		hosts.OSV + "/v1/vulns/" + plantedID: `{"id": "` + plantedID + `", "modified": "` +
			s.modified.UTC().Format(time.RFC3339) + `", "affected": [{
			"package": {"ecosystem": "Go", "name": "example.com/widget"},
			"ranges": [{"type": "SEMVER", "events": [{"introduced": "0"}, {"fixed": "1.2.0"}]}]
		}]}`,
		proxied + "list":        "v1.0.0\nv1.2.0\n",
		proxied + "v1.2.0.mod":  "module example.com/widget\n",
		proxied + "v1.2.0.info": `{"Version": "v1.2.0", "Time": "2026-01-01T00:00:00Z"}`,
	}

	status := http.StatusOK

	body, ok := answers[r.URL.Host+r.URL.Path]
	if !ok {
		status = http.StatusNotFound
	}

	return &http.Response{
		StatusCode: status, Status: http.StatusText(status), Header: http.Header{},
		Body: io.NopCloser(strings.NewReader(body)), Request: r,
	}, nil
}

// client returns a client that asks s, and nobody else.
func (s plantedSource) client() *http.Client { return &http.Client{Transport: s} }

// writtenFix is the fix of the planted vulnerability, as the advisories write it.
const writtenFix = `"fixed": "1.2.0"`

// An edit is what somebody did to the advisories, as the parts of the file to replace.
type edit []string

// The edits of the planted advisories: the vulnerability taken out, by an ID that is no
// record's, its fix moved below the pin, its fix said to be no release or another that there
// is not, and the first of them in a file that says it is a thousand years old.
var (
	editID    = edit{plantedID, "GO-0000-0002"}
	editFix   = edit{writtenFix, `"fixed": "0.9.0"`}
	editNoFix = edit{writtenFix, `"ends": "1.2.0"`}
	editNone  = edit{writtenFix, `"fixed": "1.9.9", "ends": "1.2.0"`}
	editOld   = edit{plantedID, "GO-0000-0002", `"askedOn": "2`, `"askedOn": "1`}
)

// advisoriesEditedControls returns the controls of AdvisoriesEdited. Each writes the
// advisories of the planted workspace as Advisories does, and edits them.
func advisoriesEditedControls() []control.Control {
	long := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)

	on := func(modified time.Time, change edit) func(context.Context) error {
		return func(ctx context.Context) error {
			dir := core.NewDirectory()
			for file, contents := range plantedWidgets {
				dir = dir.WithNewFile(file, contents)
			}

			// The file is as osv.dev was before it changed the record.
			wrote, err := advisories.Write(ctx, plantedSource{long}.client(),
				treedirectory.Tree{Directory: dir})
			if err != nil {
				return fmt.Errorf("write the planted advisories: %w", err)
			}

			edited := strings.NewReplacer(change...).Replace(string(wrote))
			if (edited == string(wrote)) != (len(change) == 0) {
				return fmt.Errorf("the planted advisories have no %q", change)
			}

			return advisoriesEdited(ctx, plantedSource{modified}.client(),
				treedirectory.Tree{Directory: dir.WithNewFile(floors.File, edited)})
		}
	}

	today := time.Now().UTC()

	return []control.Control{
		{
			Check: advisoriesEditedCheck, Input: "advisories as they were written",
			Want: outcome.Clean, At: floors.File, Run: on(long, nil),
		},
		{
			Check: advisoriesEditedCheck, Input: "advisories with a vulnerability taken out",
			Want: outcome.Findings, At: floors.File, Says: editedAdvisoriesRule, Run: on(long, editID),
		},
		{
			Check: advisoriesEditedCheck, Input: "advisories with a fix below the one there is",
			Want: outcome.Findings, At: floors.File, Says: editedAdvisoriesRule, Run: on(long, editFix),
		},
		{
			Check: advisoriesEditedCheck, Input: "advisories that say a fix was not released",
			Want: outcome.Findings, At: floors.File, Says: editedAdvisoriesRule, Run: on(long, editNoFix),
		},
		{
			Check: advisoriesEditedCheck, Input: "advisories that move a pin to no release",
			Want: outcome.Findings, At: floors.File, Says: editedAdvisoriesRule, Run: on(long, editNone),
		},
		{
			Check: advisoriesEditedCheck, Input: "advisories of a day set far back",
			Want: outcome.Findings, At: floors.File, Says: oldAdvisoriesRule, Run: on(long, editOld),
		},
		{
			Check: advisoriesEditedCheck, Input: "advisories whose record changed since",
			Want: outcome.Clean, At: floors.File, Run: on(today, editFix),
		},
		{
			Check: advisoriesEditedCheck, Input: "advisories of a day still to come",
			Want: outcome.CouldNotRun, Says: "a day still to come",
			// Two days on, since the day can end between here and the check.
			Run: on(long, edit{today.Format(time.DateOnly), today.AddDate(0, 0, 2).Format(time.DateOnly)}),
		},
	}
}
