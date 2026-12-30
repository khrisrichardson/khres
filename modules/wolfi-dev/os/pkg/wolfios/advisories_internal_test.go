// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package wolfios

import (
	"context"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/advisories"
)

// The packages, version and advisory these tests name.
const (
	// cosignPackage is the Wolfi package these tests pin.
	cosignPackage = "cosign-3"
	// gitPackage is a package none of the advisories fix.
	gitPackage = "git"
	// pinnedVersion is the version cosignPin pins.
	pinnedVersion = "3.1.6-r3"
	// firstAdvisory and the others are advisories that a fix lists.
	firstAdvisory, secondAdvisory, thirdAdvisory = "CGA-1", "CGA-2", "CGA-3"
	// ruled is why a pin stays.
	ruled = "a rule"
)

// cosignPin is a Wolfi pin, as an env.yaml writes one, at cosign-3 3.1.6-r3.
const cosignPin = "PACKAGES_WOLFI_DEV_OS_NAME_COSIGN_3: 3.1.6-r3 " +
	"# pin: pkg:apk/wolfi/cosign-3 # kpt-set: ${https://packages.wolfi.dev/os?name=cosign-3}\n"

// cosignGo is the same pin, as a pinned.go writes one.
const cosignGo = "package main\n\nconst cosignPin = \"3.1.6-r3\" // pin: pkg:apk/wolfi/cosign-3\n"

// The files these tests pin packages in.
const (
	inYAML = "a/env.yaml"
	inGo   = "b/pinned.go"
)

// A pin below a fix moves to the highest fix, and nothing else in the file
// moves.
func TestRaised(t *testing.T) {
	fixes := map[string]map[string][]string{
		cosignPackage: {fixVersion: {"CGA-88g7-m7jm-5mq7"}, "3.1.6-r9": {"CGA-gwwm-72h9-m3jr"}},
	}

	for file, contents := range map[string]string{
		inYAML: "# At 3.1.6-r3.\n" + cosignPin,
		inGo:   strings.Replace(cosignGo, "const", "// At 3.1.6-r3.\nconst", 1),
	} {
		got, _, err := raised(t.Context(), &advisories.File{Name: file, Contents: contents}, fixes, nil)
		if err != nil {
			t.Fatal(err)
		}

		before, after, _ := strings.CutLast(contents, pinnedVersion)
		if want := before + fixVersion + after; got != want {
			t.Errorf("raised =\n%s\nwant\n%s", got, want)
		}
	}
}

// A pin whose setter has no marker beside it is an error, since nothing would raise it.
func TestRaisedUnmarked(t *testing.T) {
	unmarked := strings.Replace(cosignPin, "# pin: pkg:apk/wolfi/cosign-3 ", "", 1)

	file := &advisories.File{Name: inYAML, Contents: unmarked}
	if got, _, err := raised(t.Context(), file, nil, nil); err == nil ||
		!strings.Contains(err.Error(), "has no marker beside it") {
		t.Errorf("raised of a pin with no marker = %q, %v; want an error that says so", got, err)
	}
}

// A pin at or above every fix stays, as does one whose package has no fix: a
// floor never moves a pin down.
func TestRaisedStays(t *testing.T) {
	for name, fixes := range map[string]map[string]map[string][]string{
		"every fix below": {cosignPackage: {
			"3.1.5-r0": {firstAdvisory}, pinnedVersion: {secondAdvisory},
		}},
		"no fix":  {gitPackage: {"9-r0": {thirdAdvisory}}},
		"nothing": nil,
	} {
		got, held, err := raised(t.Context(),
			&advisories.File{Name: inYAML, Contents: cosignPin}, fixes,
			func(*advisories.Pin, string) string { return ruled })
		if err != nil || got != cosignPin || len(held) != 0 {
			t.Errorf("%s: raised = %q, %v, want the pin as it was", name, got, err)
		}
	}
}

// A pin that a rule keeps from its highest fix goes to the highest one it may take, and
// what is held names the advisories that leaves.
func TestRaisedWithin(t *testing.T) {
	const part = "3.1.6-r9"

	fixes := map[string]map[string][]string{cosignPackage: {
		"3.1.6-r1": {"CGA-0"}, part: {firstAdvisory}, fixVersion: {thirdAdvisory, secondAdvisory},
	}}
	pin := advisories.Pin{
		File: inGo, Line: 3, Name: cosignPackage, Purl: "pkg:apk/wolfi/cosign-3", Version: pinnedVersion,
	}

	for _, c := range []struct {
		name  string
		takes []string
		to    string
		left  []string
	}{
		{"part of the way", []string{part}, part, []string{secondAdvisory, thirdAdvisory}},
		{"nowhere", nil, pinnedVersion, []string{firstAdvisory, secondAdvisory, thirdAdvisory}},
	} {
		got, held, err := raised(t.Context(), &advisories.File{Name: inGo, Contents: cosignGo}, fixes,
			func(of *advisories.Pin, version string) string {
				if *of == pin && slices.Contains(c.takes, version) {
					return ""
				}

				return ruled
			})
		if want := strings.Replace(cosignGo, pinnedVersion, c.to, 1); err != nil || got != want {
			t.Errorf("%s: raised = %q, %v; want %q", c.name, got, err, want)
		}

		if len(held) != 1 || held[0].Pin != pin || held[0].Kept != pin || held[0].Fix != fixVersion ||
			held[0].Version != fixVersion || held[0].Why != ruled ||
			!slices.Equal(held[0].Vulnerabilities, c.left) {
			t.Errorf("%s: held = %+v; want %s for %v", c.name, held, fixVersion, c.left)
		}
	}
}

// Of Wolfi's security database, only the pinned packages' fixes are kept,
// without the "0" that lists the advisories that never affected a package.
func TestSecurityFixes(t *testing.T) {
	db := `{"packages":[
		{"pkg":{"name":"cosign-3","secfixes":{"0":["CVE-0"],"3.1.7-r0":["CGA-2","CGA-1"]}}},
		{"pkg":{"name":"unpinned","secfixes":{"1-r0":["CGA-3"]}}}]}`

	got, err := securityFixes([]byte(db), map[string][]string{cosignPackage: {pinnedVersion}})
	if err != nil {
		t.Fatal(err)
	}

	want := map[string][]string{fixVersion: {firstAdvisory, secondAdvisory}}
	if len(got) != 1 || !maps.EqualFunc(got[cosignPackage], want, slices.Equal) {
		t.Errorf("securityFixes = %v, want %s's %v", got, cosignPackage, want)
	}
}

// Importing wolfios registers its source, which finds the pinned packages in
// every env.yaml and pinned.go and raises them through the registry, and leaves other
// files alone.
func TestAdvisoriesRegistered(t *testing.T) {
	source := tree.Files{
		inYAML: cosignPin, "b/env.yaml": "OTHER: 1 # kpt-set: ${x}\n",
		inGo: strings.Replace(cosignGo, pinnedVersion, fixVersion, 1),
	}

	i := slices.IndexFunc(advisories.Sources(), func(s advisories.Source) bool {
		return s.Name == advisoriesName
	})
	if i < 0 {
		t.Fatalf("no %s source registered", advisoriesName)
	}

	want := map[string][]string{cosignPackage: {pinnedVersion, fixVersion}}

	pinned, err := advisories.Sources()[i].Pinned(context.Background(), source)
	if err != nil || !maps.EqualFunc(pinned, want, slices.Equal) {
		t.Fatalf("Pinned = %v, %v, want %v", pinned, err, want)
	}

	section, err := json.Marshal(fixes{Packages: map[string]map[string][]string{
		cosignPackage: {fixVersion: {firstAdvisory}},
	}})
	if err != nil {
		t.Fatal(err)
	}

	file, err := json.Marshal(map[string]json.RawMessage{advisoriesName: section})
	if err != nil {
		t.Fatal(err)
	}

	for name, contents := range map[string]string{inYAML: cosignPin, inGo: cosignGo} {
		got, err := advisories.Raise(file, name, contents)
		if want := strings.Replace(contents, pinnedVersion, fixVersion, 1); err != nil || got != want {
			t.Errorf("Raise of %s = %q, %v, want %q", name, got, err, want)
		}
	}

	if got, err := advisories.Raise(file, "a/go.mod", cosignPin); err != nil || got != cosignPin {
		t.Errorf("Raise of a file Wolfi pins nothing in = %q, %v, want it unchanged", got, err)
	}
}

// overLimit returns a client whose every request a test server answers with
// a body of limit+1 bytes, one more than a read of at most limit allows.
func overLimit(t *testing.T, limit int64) *http.Client {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, strings.Repeat(" ", int(limit)+1))
	}))
	t.Cleanup(srv.Close)

	target, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}

	return &http.Client{Transport: roundTripper(func(r *http.Request) (*http.Response, error) {
		r = r.Clone(r.Context())
		r.URL.Scheme, r.URL.Host = target.Scheme, target.Host

		return http.DefaultTransport.RoundTrip(r)
	})}
}

// roundTripper is an http.RoundTripper as a function.
type roundTripper func(*http.Request) (*http.Response, error)

func (f roundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// TestSecurityLimit checks that a security database one byte over
// securityLimit fails, naming the limit, and is never read cut short.
func TestSecurityLimit(t *testing.T) {
	limit := strconv.Itoa(securityLimit)

	_, err := fetchFixes(t.Context(), overLimit(t, securityLimit), nil)
	if err == nil || !strings.Contains(err.Error(), limit) {
		t.Errorf("fetchFixes of an oversized database = %v, want a failure naming %s", err, limit)
	}
}

// Every file with a marked Wolfi pin is read, whatever its name and whether or not a setter
// names the pin, but for TOML, a test and what the .krmignore leaves out. Each is raised by
// the registered source as an env.yaml is.
func TestPinnedVersions_EveryFile(t *testing.T) {
	const tools, code = "tools.yaml", "a/main.go"

	marked := "cosign: 3.1.6-r3 # pin: pkg:apk/wolfi/cosign-3\n"
	source := tree.Files{
		tools: marked, code: strings.Replace(cosignGo, pinnedVersion, "3.1.6-r4", 1), inYAML: cosignPin,
		"npm.yaml":        "a: 1.0.0 # pin: pkg:npm/a\n",
		"a/main_test.go":  strings.Replace(cosignGo, pinnedVersion, "9-r0", 1),
		"left/tools.yaml": strings.Replace(marked, pinnedVersion, "9-r1", 1), ".krmignore": "left\n",
		"a.toml": "cosign = \"9-r2\" # pin: pkg:apk/wolfi/cosign-3\n",
	}

	files, err := pinningFiles(t.Context(), source)
	if want := []string{inYAML, code, tools}; err != nil || !slices.Equal(files, want) {
		t.Errorf("pinningFiles = %q, %v; want %q", files, err, want)
	}

	pinned, err := pinnedVersions(t.Context(), source)
	if want := []string{pinnedVersion, "3.1.6-r4"}; err != nil || len(pinned) != 1 ||
		!slices.Equal(pinned[cosignPackage], want) {
		t.Errorf("pinnedVersions = %v, %v; want %s at %q", pinned, err, cosignPackage, want)
	}

	record := []byte(`{"wolfi": {"packages": {"cosign-3": {"` + fixVersion + `": ["CGA-1"]}}}}`)

	for file, raised := range map[string]bool{tools: true, code: true, "a.toml": false} {
		got, err := advisories.Raise(record, file, source[file])
		if err != nil || strings.Contains(got, fixVersion) != raised {
			t.Errorf("Raise of %s = %q, %v; want it raised: %v", file, got, err, raised)
		}
	}
}
