// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/fetch"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/advisories"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"

	// The tests of what applies a pin's move import it, and Dagger's SDK, which tidies
	// this module with them, gives it only the packages this module imports.
	_ "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/report"
)

// What the workspace of these tests pins and locks, each with one known vulnerability.
const (
	lockedTool  = "tool"
	lockedNpm   = "widget"
	pinnedTool  = "gadget"
	lockedCrate = "sprocket"
	pinnedWolfi = "git"
	oldVersion  = "1.0.0"
	oldWolfi    = "2.48.0-r0"
	fixedWolfi  = "2.49.0-r0"
	npmLockFile = "a/package-lock.json"
	pinsFile    = "pins.yaml"
	// npmID, crateID and wolfiID are those vulnerabilities.
	npmID, crateID, wolfiID = "GHSA-0000-0000-0001", "RUSTSEC-0000-0001", "CVE-0000-0001"
)

// lockedWorkspace returns the workspace, without its advisories.
func lockedWorkspace() tree.Files {
	return tree.Files{
		npmLockFile: `{"lockfileVersion": 3, "packages": {
"": {"dependencies": {"` + lockedTool + `": "2.0.0"}},
"node_modules/` + lockedTool + `": {"version": "2.0.0"},
"node_modules/` + lockedNpm + `": {"version": "` + oldVersion + `"}}}`,
		pinsFile: pinOf("pkg:cargo/"+pinnedTool, oldVersion) +
			pinOf("pkg:apk/wolfi/"+pinnedWolfi, oldWolfi),
	}
}

// osvRecord returns osv.dev's record id of name, a package of ecosystem, which 1.1.0 fixes.
func osvRecord(id, ecosystem, name string) string {
	return `{"id": "` + id + `", "affected": [{
"package": {"ecosystem": "` + ecosystem + `", "name": "` + name + `"},
"ranges": [{"type": "SEMVER", "events": [{"introduced": "0"}, {"fixed": "1.1.0"}]}]}]}`
}

// recordedAdvisories returns the workspace's advisories.json, which has each vulnerability.
func recordedAdvisories() string {
	return `{
"asked": {"cargo": ["gadget", "sprocket"], "npm": ["tool", "widget"], "wolfi": ["git"]},
"askedOn": "2026-12-29",
"cargo": {
  "vulnerabilities": [` + osvRecord(crateID, "crates.io", lockedCrate) + `],
  "locked": {"gadget@1.0.0": {"sprocket": ["1.0.0"]}}},
"npm": {"vulnerabilities": [` + osvRecord(npmID, "npm", lockedNpm) + `]},
"wolfi": {"packages": {"git": {"` + fixedWolfi + `": ["` + wolfiID + `"]}}}}`
}

// transport is an http.RoundTripper as a function.
type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// answering has every request of the test answered by f.
func answering(t *testing.T, f transport) {
	t.Helper()

	before := fetch.RetryClient.Transport
	fetch.RetryClient.Transport = f

	t.Cleanup(func() { fetch.RetryClient.Transport = before })
}

// offline has every request of the test fail, and the test with it.
func offline(t *testing.T) {
	t.Helper()

	answering(t, func(r *http.Request) (*http.Response, error) {
		t.Errorf("asked for %s", r.URL)

		return nil, errors.New("offline")
	})
}

// crateFile returns the .crate file of the pinned crate, which publishes a Cargo.lock.
func crateFile(t *testing.T) []byte {
	t.Helper()

	const lock = `version = 4

[[package]]
name = "gadget"
version = "1.0.0"
dependencies = ["sprocket"]

[[package]]
name = "sprocket"
version = "1.0.0"
source = "registry+https://github.com/rust-lang/crates.io-index"
checksum = "aa"
`

	return packedFile(t, "gadget-1.0.0/Cargo.lock", lock)
}

// packedFile returns an archive, packed with tar and gzip, of the one file name.
func packedFile(t *testing.T, name, contents string) []byte {
	t.Helper()

	var packed bytes.Buffer

	zipped := gzip.NewWriter(&packed)
	files := tar.NewWriter(zipped)

	err := files.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: int64(len(contents))})
	if err == nil {
		_, err = io.WriteString(files, contents)
	}

	if err = errors.Join(err, files.Close(), zipped.Close()); err != nil {
		t.Fatal(err)
	}

	return packed.Bytes()
}

// online has the test's requests answered as the databases and registries would, of the same
// vulnerabilities as recordedAdvisories has.
func online(t *testing.T) {
	t.Helper()

	crate := crateFile(t)
	sum := sha256.Sum256(crate)

	npmRegistry := `{"versions": {"1.0.0": {}, "1.1.0": {}}}`
	security := `{"packages":[{"pkg":{"name":"git","secfixes":{"2.49.0-r0":["CVE-0000-0001"]}}}]}`
	index := `{"name":"sprocket","vers":"1.0.0","cksum":"aa","yanked":false}
{"name":"sprocket","vers":"1.1.0","cksum":"aa","yanked":false}
`
	apkindex := string(packedFile(t, "APKINDEX", "P:git\nV:2.49.0-r0\n\n"))

	answers := map[string]string{
		"/v1/vulns/" + npmID:          osvRecord(npmID, "npm", lockedNpm),
		"/v1/vulns/" + crateID:        osvRecord(crateID, "crates.io", lockedCrate),
		"/v1/query":                   "{}",
		"/os/security.json":           security,
		"/os/x86_64/APKINDEX.tar.gz":  apkindex,
		"/os/aarch64/APKINDEX.tar.gz": apkindex,
		"/" + lockedNpm:               npmRegistry,
		"/sp/ro/sprocket":             index,
		"/ga/dg/gadget": `{"name":"gadget","vers":"1.0.0","cksum":"` + hex.EncodeToString(sum[:]) +
			`","yanked":false}` + "\n",
	}

	answering(t, func(r *http.Request) (*http.Response, error) {
		w := httptest.NewRecorder()

		answer, ok := answers[r.URL.Path]

		switch {
		case r.URL.Path == "/v1/querybatch":
			body, err := io.ReadAll(r.Body)
			if err != nil {
				return nil, fmt.Errorf("reading the question: %w", err)
			}

			_, _ = w.WriteString(batchAnswer(string(body)))
		case strings.HasSuffix(r.URL.Path, ".crate"):
			_, _ = w.Write(crate)
		case ok:
			_, _ = w.WriteString(answer)
		default:
			t.Errorf("asked for %s", r.URL)
			w.WriteHeader(http.StatusNotFound)
		}

		return w.Result(), nil
	})
}

// batchAnswer returns osv.dev's answer to query, a batch: a vulnerability of each of its
// packages that has one.
func batchAnswer(query string) string {
	var results []string

	for _, asked := range strings.Split(query, `"name":"`)[1:] {
		name, _, _ := strings.Cut(asked, `"`)

		switch name {
		case lockedNpm:
			results = append(results, `{"vulns":[{"id":"`+npmID+`"}]}`)
		case lockedCrate:
			results = append(results, `{"vulns":[{"id":"`+crateID+`"}]}`)
		default:
			results = append(results, "{}")
		}
	}

	return `{"results":[` + strings.Join(results, ",") + `]}`
}

// judgedPackages returns what judgePackages finds in workspace, a line each, with when its
// advisories were written.
func judgedPackages(
	ctx context.Context, workspace tree.Tree,
) (found []string, written string, err error) {
	run := outcome.NewRun("test", "1")
	written, err = judgePackages(ctx, run, workspace)

	for _, r := range run.Results {
		found = append(found, *r.Message.Text)
	}

	return found, written, err
}

// allFound returns what is found in workspace of each kind, and the days said.
func allFound(t *testing.T, workspace tree.Tree) (found, written []string) {
	t.Helper()

	packages, wolfiOn, err := judgedPackages(t.Context(), workspace)
	if err != nil {
		t.Errorf("packages: %v", err)
	}

	npm, err := npmFindings(t.Context(), workspace)
	if err != nil {
		t.Fatalf("npm: %v", err)
	}

	_, crates, err := pinnedCrateFindings(t.Context(), workspace)
	if err != nil {
		t.Fatalf("crates: %v", err)
	}

	if err := unjudged(slices.Concat(npm.unasked, crates.unasked)); err != nil {
		t.Error(err)
	}

	found = packages

	for _, f := range slices.Concat(npm.found, crates.found) {
		found = append(found, strings.Join([]string{string(f.kind), f.owner, f.id, f.dependency}, " "))
	}

	return found, []string{wolfiOn, npm.written, crates.written}
}

// wantFound is what each check finds in lockedWorkspace.
var wantFound = []string{
	"pinned Wolfi package git 2.48.0-r0 is affected by CVE-0000-0001, " +
		"which 2.49.0-r0 fixes: move its pin",
	"npm tool GHSA-0000-0000-0001 widget 1.0.0",
	"crate gadget RUSTSEC-0000-0001 sprocket 1.0.0",
}

// With an advisories.json, the checks judge by it alone, with no request, and find the same a
// month later.
func TestJudgedByTheFile(t *testing.T) {
	offline(t)

	workspace := lockedWorkspace()
	workspace[advisories.Recording] = recordedAdvisories()

	const on = "advisories.json was written on 2026-12-29"

	synctest.Test(t, func(t *testing.T) {
		for range 2 {
			found, written := allFound(t, workspace)
			if !slices.Equal(found, wantFound) || !slices.Equal(written, []string{on, on, on}) {
				t.Errorf("%s: found %q, %q; want %q", time.Now(), found, written, wantFound)
			}

			time.Sleep(31 * 24 * time.Hour)
		}
	})
}

// Without one, the checks ask now, and find the same.
func TestJudgedNow(t *testing.T) {
	online(t)

	found, written := allFound(t, lockedWorkspace())
	if !slices.Equal(found, wantFound) || !slices.Equal(written, []string{"", "", ""}) {
		t.Errorf("found %q, %q; want %q", found, written, wantFound)
	}
}

// What the file was not asked about is named and not judged, and the rest is.
func TestNotAskedAbout(t *testing.T) {
	offline(t)

	for name, c := range map[string]struct {
		drop, with string
		// unasked is what each check names: packages, npm tools and crates, or "" for none.
		wolfi, npm, crates string
	}{
		"nothing is left out": {},
		"a file of nothing": {
			drop: recordedAdvisories(), with: "{}",
			wolfi: pinnedWolfi, npm: "tool, widget", crates: "what gadget 1.0.0 locks",
		},
		"an ecosystem's section": {
			drop: `"npm": {"vuln`, with: `"other": {"vuln`, npm: "tool, widget",
		},
		"a pinned package": {drop: `["git"]`, with: `[]`, wolfi: pinnedWolfi},
		"a locked package": {drop: `["tool", "widget"]`, with: `["tool"]`, npm: lockedNpm},
		"a locked crate":   {drop: `["gadget", "sprocket"]`, with: `["gadget"]`, crates: lockedCrate},
		"another version of a pinned crate": {
			drop: "gadget@1.0.0", with: "gadget@0.9.0", crates: "what gadget 1.0.0 locks",
		},
	} {
		workspace := lockedWorkspace()
		workspace[advisories.Recording] = strings.Replace(recordedAdvisories(), c.drop, c.with, 1)

		found, _, packagesErr := judgedPackages(t.Context(), workspace)

		if want := wantFound[:1]; (c.wolfi == "") != slices.Equal(found, want) {
			t.Errorf("%s: packages found %q", name, found)
		}

		npm, npmErr := npmFindings(t.Context(), workspace)
		_, crates, cratesErr := pinnedCrateFindings(t.Context(), workspace)

		if err := errors.Join(npmErr, cratesErr); err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		for _, judged := range []struct {
			err  error
			want string
		}{
			{packagesErr, c.wolfi}, {unjudged(npm.unasked), c.npm}, {unjudged(crates.unasked), c.crates},
		} {
			got := ""
			if judged.err != nil {
				got = judged.err.Error()
			}

			want := ""
			if judged.want != "" {
				want = "advisories.json was not asked about: " + judged.want +
					"; write it again with dagger generate pins/advisories"
			}

			if got != want {
				t.Errorf("%s: unjudged: %q; want %q", name, got, want)
			}
		}
	}
}

// A crate that publishes no lock can't be judged, by the file as without it, and a file that
// can't be read is no file of no vulnerabilities.
func TestFileUnreadable(t *testing.T) {
	offline(t)

	for name, c := range map[string]struct{ drop, with, says string }{
		"no lock is published": {
			drop: `{"sprocket": ["1.0.0"]}`, with: "null", says: "publishes no Cargo.lock",
		},
		"no JSON": {drop: "{", with: "<", says: "parse the advisories"},
		"a section of another form": {
			drop: `"cargo": {`, with: `"cargo": [], "x": {`, says: "read the advisories",
		},
	} {
		workspace := lockedWorkspace()
		workspace[advisories.Recording] = strings.Replace(recordedAdvisories(), c.drop, c.with, 1)

		if _, _, err := pinnedCrateFindings(t.Context(), workspace); err == nil ||
			!strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %v; want an error with %q", name, err, c.says)
		}
	}
}

// A statement that accepts what nothing has may be of a package that was not judged, so it
// is reported only once every one was.
func TestVerdictUnjudged(t *testing.T) {
	acc := []accepted{{
		Npm: lockedTool, IDs: []string{npmID}, Reason: why, File: npmLockFile, Kept: true,
	}}

	judged := &judgedLocks{}
	if got := judged.verdict(npmKind, acc, ""); len(got) != 1 ||
		got[0].rule != ruleAcceptanceOutlives {
		t.Errorf("verdict = %v, want the statement that outlives its finding", got)
	}

	for _, judged := range []judgedLocks{
		{unasked: []string{lockedNpm}}, {elsewhere: []string{lockedNpm}},
	} {
		if got := judged.verdict(npmKind, acc, ""); len(got) != 0 {
			t.Errorf("verdict with a package unjudged = %v, want nothing", got)
		}
	}
}

// With registries named in place of the public ones, the checks find the same and ask none of
// the public ones.
func TestJudgedNow_Registries(t *testing.T) {
	online(t)

	public := fetch.RetryClient.Transport

	asked := map[string]bool{}

	answering(t, func(r *http.Request) (*http.Response, error) {
		asked[r.URL.Host] = true

		if r.URL.Path == "/config.json" {
			w := httptest.NewRecorder()
			_, _ = w.WriteString(`{"dl": "https://dl.example.com/{crate}-{version}.crate"}`)

			return w.Result(), nil
		}

		return public.RoundTrip(r)
	})

	workspace := lockedWorkspace()
	workspace[policy.File] = `packageRules:
- {description: a, matchDatasources: [npm], registryUrls: ['https://npm.example.com']}
- {description: b, matchDatasources: [crate], registryUrls: ['sparse+https://crates.example.com/']}
- {description: c, matchDatasources: [apk], registryUrls: ['https://a.example.com/os?arch=x86_64']}
`

	found, _ := allFound(t, workspace)
	if !slices.Equal(found, wantFound) {
		t.Errorf("found %q; want %q", found, wantFound)
	}

	want := []string{
		"a.example.com", "api.osv.dev", "crates.example.com", "dl.example.com", "npm.example.com",
	}
	if got := slices.Sorted(maps.Keys(asked)); !slices.Equal(got, want) {
		t.Errorf("asked %q; want %q", got, want)
	}
}
