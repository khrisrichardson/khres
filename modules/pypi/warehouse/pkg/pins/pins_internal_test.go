// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package pins

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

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

	// inForm is the type of an answer in the JSON form, and ofTool what each answer about tool
	// starts with.
	inForm = "application/vnd.pypi.simple.v1+json"
	ofTool = `{"meta": {"api-version": "1.4"}, "name": "my-tool", `
)

// releases is an answer about tool: one release for each way that one can stand.
const releases = ofTool + `"project-status": {"status": "active"},
	"versions": ["1.0", "1.1", "1.2", "1.3", "1.4", "1.5"],
	"files": [
		{"filename": "my_tool-1.0-py3-none-any.whl", "yanked": false},
		{"filename": "my_tool-1.0.tar.gz", "yanked": false},
		{"filename": "my_tool-1.1-cp314-cp314-win_amd64.whl", "yanked": "it \"deletes\" files"},
		{"filename": "my_tool-1.1.tar.gz", "yanked": false},
		{"filename": "my-tool-1.2.tar.gz", "yanked": true},
		{"filename": "my-tool-1.4.win32.exe", "yanked": false},
		{"filename": "my_tool-1.5.0.tar.gz"},
		{"filename": "my_tool-1.6.tar.gz"}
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
	read := standing(&simple.Index{URL: indexOfTool(t, inForm+"; charset=utf-8", releases)})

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
			URL: indexOfTool(t, inForm, strings.Replace(releases, `"active"`, `"`+status+`"`, 1)),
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
		"no type":          {"", releases, "and not in the JSON form"},
		"plain JSON":       {"application/json", releases, "and not in the JSON form"},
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

	mirror := indexOfTool(t, inForm, releases)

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

	const own = "https://own.example.com/simple"

	got, err := read(ctx, tool+"?repository_url="+own, first)
	if err == nil || !strings.Contains(err.Error(), "its purl names "+own) {
		t.Errorf("a package of another index = %+v, %v; want an error that names it", got, err)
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
