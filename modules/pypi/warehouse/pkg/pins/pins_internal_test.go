// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package pins

import (
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/advisories"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/advisories/marked"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/apply"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
	"github.com/khrisrichardson/khres/modules/pypi/warehouse/pkg/pins/internal/simple"
)

const (
	tool   = "my-tool"
	first  = "1.0"
	second = "1.1"

	// ownIndex is another index than PyPI.
	ownIndex = "https://own.example.com/simple"

	// inForm is the type of an answer in the JSON form, and ofTool what each answer about tool
	// starts with.
	inForm = "application/vnd.pypi.simple.v1+json"
	ofTool = `{"meta": {"api-version": "1.4"}, "name": "my-tool", `
)

// listed is an answer about tool: one release for each way that one can stand.
const listed = ofTool + `"project-status": {"status": "active"},
	"versions": ["1.0", "1.1", "1.2", "1.3", "1.4", "1.5", "2.0rc1"],
	"files": [
		{"filename": "my_tool-1.0-py3-none-any.whl", "upload-time": "2026-01-03T00:00:00.5Z"},
		{"filename": "my_tool-1.0.tar.gz", "yanked": false, "upload-time": "2026-01-02T00:00:00Z"},
		{"filename": "my_tool-1.1-cp314-cp314-win_amd64.whl", "yanked": "it \"deletes\" files"},
		{"filename": "my_tool-1.1.tar.gz", "yanked": false},
		{"filename": "my-tool-1.2.tar.gz", "yanked": true},
		{"filename": "my-tool-1.4.win32.exe", "yanked": false},
		{"filename": "my_tool-1.5.0.tar.gz"},
		{"filename": "my_tool-1.6.tar.gz"},
		{"filename": "my_tool-2.0rc1.tar.gz"}
	]}`

// indexOfTool serves body, of a content type, about tool at /simple, and nothing of any other.
func indexOfTool(t *testing.T, kind, body string) string {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Accept") != inForm {
			t.Errorf("%s asked for %q", r.URL, r.Header.Get("Accept"))
		}

		switch r.URL.Path {
		case "/simple/" + tool + "/":
			w.Header().Set("Content-Type", kind)
			_, _ = io.WriteString(w, body)
		case "/simple/closed/":
			w.WriteHeader(http.StatusForbidden)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	return srv.URL + "/simple"
}

// A release with files is in good standing, however its version is written, and one that is
// withdrawn in part, has no file, or isn't there is not, with why.
func TestStanding(t *testing.T) {
	read := standing(&simple.Index{URL: indexOfTool(t, inForm+"; charset=utf-8", listed)})

	for _, c := range []struct {
		name, version string
		want          apply.Standing
	}{
		{tool, first, apply.Standing{}},
		{tool, "1.0.0", apply.Standing{}},
		{tool, "1.5", apply.Standing{}},
		{tool, "1.6", apply.Standing{}},
		{tool, second, apply.Standing{
			Withdrawn: `its publisher yanked it, saying "it \"deletes\" files"`,
		}},
		{tool, "1.2", apply.Standing{Withdrawn: "its publisher yanked it"}},
		{tool, "1.3", apply.Standing{Missing: "PyPI has no file of it that pip installs"}},
		{tool, "1.4", apply.Standing{Missing: "PyPI has no file of it that pip installs"}},
		{tool, "9.0", apply.Standing{Missing: "PyPI does not list it"}},
		{"none", first, apply.Standing{Missing: "PyPI has no such package"}},
	} {
		if got, err := read(t.Context(), c.name, c.version); err != nil || got != c.want {
			t.Errorf("%s %s = %+v, %v; want %+v", c.name, c.version, got, err, c.want)
		}
	}

	if got, err := read(t.Context(), "closed", first); err == nil {
		t.Errorf("an index that refuses = %+v; want an error", got)
	}
}

// A package in quarantine has no release to move to, and another status says nothing of its
// releases.
func TestStanding_Status(t *testing.T) {
	for status, kept := range map[string]bool{"quarantined": true, "archived": false} {
		read := standing(&simple.Index{
			URL: indexOfTool(t, inForm, strings.Replace(listed, `"active"`, `"`+status+`"`, 1)),
		})

		got, err := read(t.Context(), tool, first)
		if err != nil || strings.Contains(got.Withdrawn, "quarantined") != kept || got.Missing != "" {
			t.Errorf("of a package that is %s = %+v, %v", status, got, err)
		}
	}
}

// An answer that can't be read for what it says of a release is an error, and no standing.
func TestStanding_Unreadable(t *testing.T) {
	for name, c := range map[string]struct{ kind, body, says string }{
		"HTML":             {"text/html", "<!DOCTYPE html>", `in "text/html", and not`},
		"no type":          {"", listed, "and not in the JSON form"},
		"plain JSON":       {"application/json", listed, "and not in the JSON form"},
		"no JSON":          {inForm, "<html>", "invalid character"},
		"another version":  {inForm, `{"meta": {"api-version": "2.0"}}`, `is of version "2.0"`},
		"no version":       {inForm, `{}`, `is of version ""`},
		"yanked by number": {inForm, ofTool + `"files": [{"yanked": 1}]}`, "neither true, false nor a"},
	} {
		read := standing(&simple.Index{URL: indexOfTool(t, c.kind, c.body)})
		if got, err := read(t.Context(), tool, first); err == nil ||
			!strings.Contains(err.Error(), c.says) {
			t.Errorf("%s = %+v, %v; want an error that says %q", name, got, err, c.says)
		}
	}
}

// The index that the policy names is asked in place of PyPI, and a package whose purl names
// another is asked about nowhere.
func TestStanding_Policy(t *testing.T) {
	public := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		t.Errorf("PyPI was asked for %s", r.URL)
	}))
	t.Cleanup(public.Close)

	mirror := indexOfTool(t, inForm, listed)

	rules, err := policy.Read("packageRules:\n- {description: why, matchDatasources: [pypi], " +
		"registryUrls: ['" + mirror + "/']}\n")
	if err != nil {
		t.Fatal(err)
	}

	read, ctx := standing(&simple.Index{URL: public.URL}), policy.With(t.Context(), rules)

	for name, want := range map[string]apply.Standing{
		tool: {}, "none": {Missing: mirror + " has no such package"},
	} {
		if got, readErr := read(ctx, name, first); readErr != nil || got != want {
			t.Errorf("%s = %+v, %v; want %+v", name, got, readErr, want)
		}
	}

	got, err := read(ctx, tool+"?repository_url="+ownIndex, first)
	if err == nil || !strings.Contains(err.Error(), "its purl names "+ownIndex) {
		t.Errorf("a package of another index = %+v, %v; want an error that names it", got, err)
	}
}

// The releases that a pin may be raised to are those with a file that pip installs, each with
// when its last file was published, whether it is withdrawn and whether it is a pre-release.
func TestReleases(t *testing.T) {
	of := func(body, name string) ([]marked.Release, error) {
		return releases(&simple.Index{URL: indexOfTool(t, inForm, body)})(t.Context(), name)
	}

	got, err := of(listed, tool)
	want := []marked.Release{
		{Version: first, Published: time.Date(2026, 1, 3, 0, 0, 0, 5e8, time.UTC)},
		{Version: second, Withdrawn: true},
		{Version: "1.2", Withdrawn: true},
		{Version: "1.5"},
		{Version: "2.0rc1", Early: true},
		{Version: "1.6"},
	}

	if err != nil || !slices.Equal(got, want) {
		t.Errorf("releases = %+v, %v; want %+v", got, err, want)
	}

	got, err = of(strings.Replace(listed, `"active"`, `"quarantined"`, 1), tool)
	if err != nil || len(got) != len(want) ||
		slices.ContainsFunc(got, func(r marked.Release) bool { return !r.Withdrawn }) {
		t.Errorf("of a package in quarantine = %+v, %v; want each withdrawn", got, err)
	}

	if got, err := of(listed, "none"); err != nil || len(got) != 0 {
		t.Errorf("of no package = %+v, %v; want none", got, err)
	}

	if got, err := of(listed, "closed"); err == nil {
		t.Errorf("of an index that refuses = %+v; want an error", got)
	}
}

// A pin of a version that a vulnerability affects is raised to the fix, by PEP 440's order, and
// one of another index, which may have another package of that name, is not.
func TestAdvisories(t *testing.T) {
	const file, record = "a.yaml", `{"asked": {"pypi": ["my-tool"]}, "pypi": {"vulnerabilities": [{
		"id": "PYSEC-1", "affected": [{
			"package": {"ecosystem": "PyPI", "name": "my-tool"},
			"ranges": [{"type": "ECOSYSTEM", "events": [{"introduced": "1.0"}, {"fixed": "1.10"}]}]
		}]}]}}`

	pin := func(version, of string) string { return "a: " + version + " # pin: " + purls + of + "\n" }

	for from, to := range map[string]string{
		pin("1.9", tool): pin("1.10", tool), pin("1.10rc1", tool): pin("1.10", tool),
		pin("1.10.post1", tool): pin("1.10.post1", tool), pin("1.0.dev1", tool): pin("1.0.dev1", tool),
		pin("1.9", "other"):                          pin("1.9", "other"),
		pin("1.9", tool+"?repository_url="+ownIndex): pin("1.9", tool+"?repository_url="+ownIndex),
	} {
		if got, err := advisories.Raise([]byte(record), file, from); err != nil || got != to {
			t.Errorf("%q is raised to %q, %v; want %q", from, got, err, to)
		}
	}

	if got, err := advisories.Raise([]byte(record), file, pin("latest", tool)); err == nil {
		t.Errorf("latest is raised to %q; want an error", got)
	}

	judged, _, err := advisories.Judged(file,
		[]string{purls + tool, purls + tool + "?repository_url=" + ownIndex})
	if err != nil || !slices.Equal(judged, []string{purls + tool}) {
		t.Errorf("judged are %q, %v; want the one at PyPI", judged, err)
	}
}

// Importing this package registers what reads the versions of Python packages and their order,
// and a version that has none is said to have none.
func TestRegistered(t *testing.T) {
	if apply.RegisteredVersions()[purls] == nil {
		t.Error("the versions have no reader")
	}

	compare, ok := khrespins.OrderOfPin(&marker.Pin{Purl: purls + tool})
	if !ok {
		t.Fatal("no order is registered")
	}

	if order, err := compare("1.9", "1.10rc1"); err != nil || order >= 0 {
		t.Errorf("1.9 against 1.10rc1 = %d, %v; want it below", order, err)
	}

	if order, err := compare("latest", "latest"); err == nil {
		t.Errorf("latest against latest = %d; want no order", order)
	}

	if _, ok := khrespins.OrderOfPin(&marker.Pin{Purl: "pkg:hex/" + tool}); ok {
		t.Error("the order is for another kind of package too")
	}
}

// A name that PyPI takes for another is read as the one it goes by, when a purl itself has no
// other for it, and is refused with the one to write otherwise.
func TestMarker_Name(t *testing.T) {
	read := func(name string) ([]marker.Pin, error) {
		return marker.Read("a.yaml", "a: 1.0 # pin: "+purls+name+"\n")
	}

	for _, name := range []string{tool, "My-Tool", "my_tool"} {
		if pins, err := read(name); err != nil || len(pins) != 1 || pins[0].Purl != purls+tool {
			t.Errorf("%s: %+v, %v; want %s", name, pins, err, tool)
		}
	}

	for _, name := range []string{"my.tool", "my--tool", "My-_.Tool"} {
		if pins, err := read(name); err == nil ||
			!strings.Contains(err.Error(), "that package is "+tool) {
			t.Errorf("%s: %+v, %v; want %s", name, pins, err, tool)
		}
	}
}
