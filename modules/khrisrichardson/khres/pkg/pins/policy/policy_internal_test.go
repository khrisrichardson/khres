// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package policy

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/hosts"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
)

const (
	talos      = "pkg:github/siderolabs/talos"
	talosImage = "pkg:oci/talos?repository_url=ghcr.io/siderolabs/talos"
	leaks      = "pkg:github/betterleaks/betterleaks"
	cxx        = "pkg:apk/wolfi/libstdc++"
	bareFile   = "env.yaml"
	stableFile = "modules/siderolabs/talos/cmd/talosctl/env.yaml"
	nextFile   = "modules/siderolabs/talos/cmd/validate/env.yaml"
	anyVersion = "*"
)

// rules state a policy per kind, and another for one of Talos's two pins, by its file.
const rules = `
packageRules:
- description: every kind
  matchDepNames: ["pkg:github/**", "pkg:oci/**"]
  allowedVersions: "*"
- description: Talos's next release
  matchDepNames: [pkg:github/siderolabs/talos]
  matchFileNames: ["modules/siderolabs/talos/cmd/validate/*"]
  ignoreUnstable: false
  minimumReleaseAge: 0 days
- description: v2 has no generator
  matchDepNames: [pkg:github/betterleaks/betterleaks]
  allowedVersions: "< 2.0.0"
  minimumReleaseAge: 7 days
`

// approvals has some of the pins of rules wait for approval, and then not one of them.
const approvals = `- description: a step of its own moves them
  matchDepNames: ["pkg:github/siderolabs/**"]
  dependencyDashboardApproval: true
- description: but for the next release
  matchFileNames: ["modules/siderolabs/talos/cmd/validate/*"]
  dependencyDashboardApproval: false
`

func parsed(t *testing.T, contents string) *Policy {
	t.Helper()

	p, err := Read(contents)
	if err != nil {
		t.Fatal(err)
	}

	return p
}

// canonical returns purl as a pin holds it.
func canonical(t *testing.T, purl string) string {
	t.Helper()

	c, err := marker.Canonical(purl)
	if err != nil {
		t.Fatal(err)
	}

	return c
}

// A pin's package is matched however the rule or the pin's marker escapes it.
func TestMatchPackage(t *testing.T) {
	for _, purl := range []string{talos, talosImage, cxx, "pkg:npm/@scope/a"} {
		for _, name := range []string{purl, canonical(t, purl)} {
			if !matchPackage(name, canonical(t, purl)) {
				t.Errorf("%q does not match itself as %q", purl, name)
			}
		}
	}

	for name, purl := range map[string]string{
		"pkg:npm/@scope/*": "pkg:npm/@scope/a",
		"pkg:oci/talos?repository_url=ghcr.io/siderolabs/*": talosImage,
		"pkg:oci/**": talosImage,
		"pkg:generic/*?vcs_url=git+https://git.example/**": "pkg:generic/a" +
			"?vcs_url=git%2Bhttps://git.example/b/a",
	} {
		if !matchPackage(name, canonical(t, purl)) {
			t.Errorf("%q does not match %q", name, purl)
		}
	}

	if matchPackage(talos, canonical(t, talosImage)) {
		t.Error("the repository's purl matches the image's")
	}
}

// A pattern may write a package as its host shows it where a purl puts that in lower case, and
// has the package's own capitals where a purl keeps them, as an address does.
func TestMatchPackage_Capitals(t *testing.T) {
	const (
		tool = "pkg:golang/example.com/Team/tool?vcs_url=git+https://git.example/Team/tool"
		of   = "pkg:golang/example.com/Team/*?vcs_url=git+https://git.example/"
	)

	for _, c := range []struct {
		name, purl string
		want       bool
	}{
		{"pkg:github/MyOrg/*", "pkg:github/MyOrg/Tool", true},
		{"pkg:github/MyOrg/T*", "pkg:github/myorg/tool", true},
		{"pkg:golang/github.com/Azure/**", "pkg:golang/github.com/Azure/azure-sdk-for-go/sdk", true},
		{"pkg:golang/**/Masterminds/*", "pkg:golang/github.com/Masterminds/semver", true},
		{"pkg:github/MyOrg/Tool#Cmd/*", "pkg:github/MyOrg/Tool#Cmd/x", true},
		{"pkg:github/MyOrg/Tool#cmd/*", "pkg:github/MyOrg/Tool#Cmd/x", false},
		{of + "Team/**", tool, true},
		{of + "team/**", tool, false},
		{"pkg:npm/@Scope/*", "pkg:npm/@scope/tool", false},
		{"pkg:generic/Tool*", "pkg:generic/tool", false},
		{"pkg:generic/Tool*", "pkg:generic/Tool", true},
	} {
		if got := matchPackage(c.name, canonical(t, c.purl)); got != c.want {
			t.Errorf("%q matches %q: %t, want %t", c.name, c.purl, got, c.want)
		}
	}
}

// A pin follows each rule that matches it, the later ones over the earlier, option by
// option, and two pins of one package may differ by their file.
func TestFor(t *testing.T) {
	p := parsed(t, rules+approvals)
	age := func(n int) *int { return &n }

	for _, c := range []struct {
		purl, file string
		want       Update
	}{
		{
			talos, stableFile,
			Update{AllowedVersions: anyVersion, Approval: "a step of its own moves them"},
		},
		{
			talos, nextFile,
			Update{AllowedVersions: anyVersion, PreReleases: true, ReleaseAgeDays: age(0)},
		},
		{talosImage, nextFile, Update{AllowedVersions: anyVersion}},
		{
			leaks, stableFile,
			Update{AllowedVersions: "< 2.0.0", ReleaseAgeDays: age(7)},
		},
		{"pkg:npm/prettier", stableFile, Update{}},
	} {
		got := p.For(&marker.Pin{Purl: canonical(t, c.purl), File: c.file})
		if got.AllowedVersions != c.want.AllowedVersions || got.PreReleases != c.want.PreReleases ||
			got.Approval != c.want.Approval ||
			(got.ReleaseAgeDays == nil) != (c.want.ReleaseAgeDays == nil) ||
			got.ReleaseAgeDays != nil && *got.ReleaseAgeDays != *c.want.ReleaseAgeDays {
			t.Errorf("%s in %s: %+v, want %+v", c.purl, c.file, got, c.want)
		}
	}
}

// A pin waits for a release with a date unless a rule says otherwise, and a later rule may
// take that back.
func TestFor_Undated(t *testing.T) {
	const (
		first = "packageRules:\n- description: a branch has no dates\n" +
			"  matchDepNames: ['pkg:github/**']\n  minimumReleaseAgeBehaviour: "
		second = "\n- description: but for one\n  matchDepNames: [" + leaks + "]\n" +
			"  minimumReleaseAgeBehaviour: "
	)

	for contents, want := range map[string][2]bool{
		first + DateRequired:                         {},
		first + DateOptional:                         {true, true},
		first + DateOptional + second + DateRequired: {true, false},
		first + DateOptional + "\n" + approvals:      {true, true},
		first + DateRequired + second + DateOptional: {false, true},
	} {
		p := parsed(t, contents)

		for i, purl := range []string{talos, leaks} {
			if got := p.For(&marker.Pin{Purl: purl, File: bareFile}).Undated; got != want[i] {
				t.Errorf("%s by %q: undated %v, want %v", purl, contents, got, want[i])
			}
		}
	}
}

// A rule holds until its day begins, in UTC, whatever the clock's zone. From then on the
// rules before it decide, and Passed names it.
func TestOn(t *testing.T) {
	const day = `packageRules:
- description: any
  matchDepNames: [pkg:npm/prettier]
  allowedVersions: "*"
- description: version 4 breaks the tables
  matchDepNames: [pkg:npm/prettier]
  matchJsonata: ["$now() < '2027-06-01'"]
  allowedVersions: "< 4.0.0"
`

	p := parsed(t, day)
	pin := &marker.Pin{Purl: "pkg:npm/prettier"}
	june := time.Date(2027, time.June, 1, 0, 0, 0, 0, time.UTC)

	for name, c := range map[string]struct {
		now   time.Time
		holds bool
	}{
		"long before":           {june.AddDate(-1, 0, 0), true},
		"the end of 31 May":     {june.Add(-time.Nanosecond), true},
		"the start of 1 June":   {june, false},
		"long after":            {june.AddDate(1, 0, 0), false},
		"1 June, 31 May in UTC": {june.Add(-time.Hour).In(time.FixedZone("", 2*60*60)), true},
		"31 May, 1 June in UTC": {june.Add(time.Hour).In(time.FixedZone("", -2*60*60)), false},
	} {
		want, passed := anyVersion, []string{
			"packageRules[1] (version 4 breaks the tables) held until 2027-06-01",
		}
		if c.holds {
			want, passed = "< 4.0.0", nil
		}

		if got := p.On(c.now).For(pin).AllowedVersions; got != want {
			t.Errorf("%s: the pin may move to %s, want %s", name, got, want)
		}

		if got := p.Passed(c.now); !slices.Equal(got, passed) {
			t.Errorf("%s: Passed = %q, want %q", name, got, passed)
		}
	}

	if got := p.For(pin).AllowedVersions; got != "< 4.0.0" {
		t.Errorf("with no day the pin may move to %s, want the dated rule to hold", got)
	}
}

// The one condition a rule may state is the day it holds until.
func TestRead_Condition(t *testing.T) {
	const rule = "packageRules:\n- description: why\n  matchDepNames: [pkg:npm/prettier]\n" +
		"  allowedVersions: '*'\n  matchJsonata: "

	for _, condition := range []string{
		`["$now() > '2027-06-01'"]`,
		`["$now() <= '2027-06-01'"]`,
		`["'2027-06-01' > $now()"]`,
		`["$now() < '2027-02-30'"]`,
		`["$now() < '2027-6-1'"]`,
		`["$now() < '2027-06-01T12:00:00Z'"]`,
		`["$now() < '2027-06-01' or true"]`,
		`["$now() < '2027-06-01'", "$now() < '2027-07-01'"]`,
		`["currentVersion = '1.0.0'"]`,
		`[""]`,
		`[]`,
	} {
		if _, err := Read(rule + condition + "\n"); err == nil ||
			!strings.Contains(err.Error(), "matchJsonata") {
			t.Errorf("Read of matchJsonata %s = %v, want an error about it", condition, err)
		}
	}
}

// A star stands for part of one path element, two for any number of them, and a name
// without a slash is a whole path, not the last element of one. Any other character is
// itself, escaped or not.
func TestMatch(t *testing.T) {
	for _, c := range []struct {
		name, value string
		want        bool
	}{
		{talos, talos, true},
		{talosImage, talosImage, true},
		{"pkg:github/siderolabs/*", talos, true},
		{"pkg:github/*", talos, false},
		{"pkg:github/**", talos, true},
		{"pkg:oci/**", talosImage, true},
		{cxx, cxx, true},
		{talos, talos + "-other", false},
		{bareFile, bareFile, true},
		{bareFile, stableFile, false},
		{"**/env.yaml", stableFile, true},
		{"app/[slug]/*.yaml", "app/[slug]/a.yaml", true},
		{"app/[slug]/*.yaml", "app/s/a.yaml", false},
		{`app/\[slug\]/a.yaml`, "app/[slug]/a.yaml", true},
		{"a?.yaml", "a?.yaml", true},
		{"b?.yaml", "bc.yaml", false},
		{"a[.yaml", "a[.yaml", true},
	} {
		if got := match(c.name, c.value); got != c.want {
			t.Errorf("match(%q, %q) = %v, want %v", c.name, c.value, got, c.want)
		}
	}
}

// A rule, or a name in one, that matches no pin is named, whichever rule covers the
// pins it was meant for.
func TestUnmatched(t *testing.T) {
	p := parsed(t, rules)
	pins := []marker.Pin{
		{Purl: talos, File: stableFile},
		{Purl: talos, File: nextFile},
		{Purl: canonical(t, talosImage), File: stableFile},
		{Purl: leaks, File: "a.yaml"},
	}

	if err := p.Unmatched(pins); err != nil {
		t.Error(err)
	}

	for dropped, want := range map[int]string{
		1: `packageRules[1] (Talos's next release): "modules/siderolabs/talos/cmd/validate/*" ` +
			"names no file with a pin",
		2: `packageRules[0] (every kind): "pkg:oci/**" names no pin's package`,
		3: `packageRules[2] (v2 has no generator): "pkg:github/betterleaks/betterleaks" ` +
			"names no pin's package",
	} {
		left := append(append([]marker.Pin{}, pins[:dropped]...), pins[dropped+1:]...)
		if err := p.Unmatched(left); err == nil || err.Error() != want {
			t.Errorf("without pin %d: %v, want %s", dropped, err, want)
		}
	}

	// Each name matches a pin, and no pin matches both.
	apart := []marker.Pin{
		{Purl: talos, File: stableFile},
		{Purl: canonical(t, talosImage), File: nextFile},
		{Purl: leaks, File: "a.yaml"},
	}
	if err := p.Unmatched(apart); err == nil || !strings.Contains(err.Error(), "in those files") {
		t.Errorf("a rule whose names match different pins: %v", err)
	}
}

// A rule that only says whether its pins wait for approval is about no move, so
// UnmatchedMoves passes it over, and Unmatched does not.
func TestUnmatchedMoves(t *testing.T) {
	const (
		approval = "packageRules:\n- {description: a, matchDepNames: [pkg:npm/a], " +
			"dependencyDashboardApproval: true"
		pinned = "pkg:npm/b"
	)

	pins := []marker.Pin{{Purl: pinned, File: bareFile}}

	for contents, moves := range map[string]bool{
		approval + "}": false, approval + ", allowedVersions: '*'}": true,
		approval + ", ignoreUnstable: true}": true, approval + ", minimumReleaseAge: 1 day}": true,
		approval + ", minimumReleaseAgeBehaviour: timestamp-optional}": true,
	} {
		p := parsed(t, contents)
		if err := p.UnmatchedMoves(pins); (err != nil) != moves {
			t.Errorf("UnmatchedMoves of %q = %v; want an error: %v", contents, err, moves)
		}

		if err := p.Unmatched(pins); err == nil {
			t.Errorf("Unmatched of %q: want an error", contents)
		}
	}
}

// What a lookup cannot follow is refused, not passed over.
func TestReadRefuses(t *testing.T) {
	const (
		listed    = "packageRules:\n- "
		named     = listed + "description: why\n  matchDepNames: [pkg:npm/a]\n  "
		why       = listed + "{allowedVersions: '*', description: why, "
		notDays   = "whole number of days"
		notAName  = "neither a name"
		notAPath  = "does not start a module path"
		noWhy     = "no description"
		notAPlace = "is no host, in lower case, or path under one"
		notGroup  = "groupName is not a name"
		regex     = "regular expression"
	)

	for contents, want := range map[string]string{
		"extends: [config:recommended]":                              "field extends not found",
		"env: {GONOSUMDB: example.com}":                              "field GONOSUMDB not found",
		"env: {GOPRIVATE: 'https://example.com/team'}":               notAPath,
		"env: {GOPRIVATE: 'example.com/a, example.com/b'}":           notAPath,
		"env: {GOPRIVATE: 'example.com/a,'}":                         notAPath,
		"env: {GOPRIVATE: '/example.com'}":                           notAPath,
		"env: {GOPRIVATE: 'example.com/[a'}":                         "cannot be read",
		"registryAliases: {'https://a.example': registry.npmjs.org}": notAPlace,
		"registryAliases: {'user@a.example': registry.npmjs.org}":    notAPlace,
		"registryAliases: {'A.example': registry.npmjs.org}":         notAPlace,
		"registryAliases: {'*.example': registry.npmjs.org}":         notAPlace,
		"registryAliases: {'/mirror': registry.npmjs.org}":           notAPlace,
		"registryAliases: {a.example: docker.io}":                    "only a mirror of",
		"registryAliases: {a.example: 'https://registry.npmjs.org'}": "only a mirror of",
		"minimumReleaseAge: 3":                                       notDays,
		"minimumReleaseAge: 2 weeks":                                 notDays,
		"minimumReleaseAge: -1 days":                                 notDays,
		"releaseAgeDays: 3":                                          "field releaseAgeDays not found",
		"packageRules: []\n---\na: b":                                "one YAML document",
		listed + "{description: a, matchDepNames: [a]}":              "(a): it states nothing",
		named + "groupName: [a]":                                     notGroup,
		named + "groupName: ''":                                      notGroup,
		named + "groupName: 3":                                       notGroup,
		listed + "{description: a, allowedVersions: a}":              "it matches every pin",
		listed + "{matchDepNames: [a], allowedVersions: a}":          noWhy,
		listed + "{description: ' ', matchDepNames: [a]}":            noWhy,
		named + "enabled: maybe":                                     "cannot unmarshal",
		named + "allowedVersions: /^1/":                              regex,
		named + "allowedVersions: '!/^1/'":                           regex,
		named + "minimumReleaseAge: 3":                               notDays,
		named + "minimumReleaseAge: 2 weeks":                         notDays,
		named + "minimumReleaseAge: -1 days":                         notDays,
		named + "minimumReleaseAgeBehaviour: optional":               `"optional" is neither`,
		why + "matchDepNames: ['/^a/']}":                             notAName,
		why + "matchDepNames: ['!a']}":                               notAName,
		why + "matchFileNames: ['']}":                                notAName,
		why + "matchFileNames: ['a\\']}":                             "cannot be read",
	} {
		if p, err := Read(contents); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Read(%q) = %+v, %v; want an error saying %q", contents, p, err, want)
		}
	}

	if p := parsed(t, "# no rule yet\n"); len(p.PackageRules) != 0 {
		t.Errorf("an empty policy has rules: %+v", p)
	}
}

// TestPolicy_ReleaseAgeDays checks that a release waits as long as the policy says of the
// workspace, three days when it says nothing, and that no rule's age is the workspace's.
func TestPolicy_ReleaseAgeDays(t *testing.T) {
	for contents, want := range map[string]int{
		"":                          3,
		"minimumReleaseAge: 0 days": 0,
		"minimumReleaseAge: 1 day":  1,
		"minimumReleaseAge: 7 days": 7,
		rules:                       3,
	} {
		p := parsed(t, contents)
		if got := p.ReleaseAgeDays(); got != want {
			t.Errorf("ReleaseAgeDays of %q = %d; want %d", contents, got, want)
		}

		if got := p.On(time.Now()).ReleaseAgeDays(); got != want {
			t.Errorf("ReleaseAgeDays of the rules of today of %q = %d; want %d", contents, got, want)
		}
	}
}

// TestStated checks that a workspace's policy is read, that one without a policy states
// nothing, and that an error names the file.
func TestStated(t *testing.T) {
	const modules = "example.com/team,*.example.net"

	p, err := Stated(t.Context(), tree.Files{File: "env:\n  GOPRIVATE: \"" + modules + "\"\n"})
	if err != nil || p.Env.GoPrivate != modules {
		t.Errorf("Stated = %+v, %v; want %s private", p, err, modules)
	}

	p, err = Stated(t.Context(), tree.Files{})
	if err != nil || p.Env.GoPrivate != "" || len(p.PackageRules) != 0 {
		t.Errorf("Stated without a policy = %+v, %v; want an empty one", p, err)
	}

	if _, err = Stated(t.Context(), tree.Files{File: "extends: []"}); err == nil ||
		!strings.Contains(err.Error(), File) {
		t.Errorf("Stated of what is no policy: %v; want an error that names %s", err, File)
	}
}

// TestPolicy_Private checks that a module is private by the start of its path, as Go
// reads GOPRIVATE, and that none is without it.
func TestPolicy_Private(t *testing.T) {
	p := parsed(t, "env: {GOPRIVATE: 'example.com/team,*.internal.example'}")

	for path, want := range map[string]bool{
		"example.com/team":            true,
		"example.com/team/lib/v2":     true,
		"git.internal.example/x":      true,
		"example.com/teammate":        false,
		"example.com":                 false,
		"golang.org/x/mod":            false,
		"github.com/example.com/team": false,
	} {
		if got := p.Private(path); got != want {
			t.Errorf("Private(%s) = %t; want %t", path, got, want)
		}
	}

	if parsed(t, "").Private("example.com/team") {
		t.Error("a module is private without a policy")
	}
}

// mirrors names a mirror of each public registry that one can be of.
const mirrors = `registryAliases:
  npm.example.com:8443/Mirror/: registry.npmjs.org
  a.example/npm: registry.npmjs.org
  a.example/crates: crates.io
  a.example/index: index.crates.io
  a.example/files: static.crates.io
  a.example/wolfi: packages.wolfi.dev
`

// An address is at a mirror of a registry by the host and the whole path elements that
// registryAliases gives it, and at none of another.
func TestPolicy_Mirrored(t *testing.T) {
	p := parsed(t, mirrors)

	for address, want := range map[string]bool{
		"https://a.example/npm":                          true,
		"https://A.example:443/npm/x/-/x-1.tgz":          true,
		"https://npm.example.com:8443/Mirror/x":          true,
		"https://npm.example.com/Mirror/x":               false,
		"https://a.example/npm-private/x":                false,
		"https://a.example/npm/../crates":                false,
		"https://a.example.example.org/npm":              false,
		"https://a.example":                              false,
		"https://a.example/crates":                       false,
		"https://a.example/npm/${NAME}":                  false,
		"a.example/npm":                                  false,
		"https://registry.npmjs.org":                     false,
		"https://other.example/a.example/npm":            false,
		"https://a.example/npm?x=https://a.example/npm/": true,
	} {
		if got := p.Mirrored(address, hosts.Npm); got != want {
			t.Errorf("Mirrored(%s) = %t, want %t", address, got, want)
		}
	}
}

// A pin that names a mirror of its own type's public registry is of the public package, and
// keeps what its marker writes. One that names anything else stays, and so does a file's.
func TestPolicy_Public(t *testing.T) {
	p := parsed(t, mirrors)

	const (
		npm, crate, git = "pkg:npm/%40o/a", "pkg:cargo/a", "pkg:apk/wolfi/git"
		at              = "?repository_url="
	)

	for purl, want := range map[string]string{
		npm + at + "https://a.example/npm":               npm,
		npm + at + "a.example/npm":                       npm,
		npm + at + "https://a.example/npm&vers=1":        npm + "?vers=1",
		crate + at + "https://a.example/crates":          crate,
		crate + at + "sparse%2Bhttps://a.example/index/": crate,
		crate + at + "https://a.example/files":           crate,
		git + at + "https://a.example/wolfi/os":          git,

		npm + at + "https://a.example/npm-private":  "",
		npm + at + "https://a.example.org/npm":      "",
		npm + at + "https://a.example/crates":       "",
		npm + at + "https://registry.npmjs.org":     "",
		crate + at + "https://a.example/npm":        "",
		git + at + "https://a.example/npm":          "",
		"pkg:apk/alpine/git" + at + "a.example/npm": "",
		"pkg:github/o/a" + at + "a.example/npm":     "",
		"pkg:golang/o/a" + at + "a.example/npm":     "",
		"pkg:oci/a" + at + "a.example/npm":          "",
		npm + "?download_url=https://a.example/npm": "",
		npm:       "",
		"no purl": "",
	} {
		if want == "" {
			want = purl
		}

		got := p.Public([]marker.Pin{{Written: purl, Purl: purl}})[0]
		if got.Written != purl || readable(t, got.Purl) != readable(t, want) {
			t.Errorf("Public of %s = %s, written %s; want %s", purl, got.Purl, got.Written, want)
		}
	}

	named := npm + at + "https://a.example/npm"
	if got := parsed(t, "").Public([]marker.Pin{{Purl: named}})[0].Purl; got != named {
		t.Errorf("Public with no mirror named = %s", got)
	}
}

// readable returns purl as marker.Readable does, or as it is when it is none.
func readable(t *testing.T, purl string) string {
	t.Helper()

	if out, err := marker.Readable(purl); err == nil {
		return out
	}

	return purl
}

// A rule is about a pin that names a mirror by the public package's name and by the name
// that the marker writes, whether or not the pin was read with the policy.
func TestFor_Mirrored(t *testing.T) {
	const public, written = "pkg:npm/a", "pkg:npm/a?repository_url=https://a.example/npm"

	for _, name := range []string{public, "pkg:npm/*", written} {
		p := parsed(t, mirrors+"packageRules:\n- {description: ours, matchDepNames: ['"+name+
			"'], enabled: false}\n")

		for _, purl := range []string{public, written} {
			pin := marker.Pin{Written: written, Purl: purl}
			if got := p.For(&pin).Disabled; got != "ours" || pin.Purl != purl {
				t.Errorf("Disabled of %s = %q by a rule for %s", pin.Purl, got, name)
			}

			pins := []marker.Pin{pin}
			if err := p.Unmatched(pins); err != nil || pins[0].Purl != purl {
				t.Errorf("Unmatched: %v, leaving %s; want %s", err, pins[0].Purl, purl)
			}
		}
	}
}

// A rule leaves its pins to something else, and a later one takes that back.
func TestFor_Disabled(t *testing.T) {
	const (
		ours   = "ours"
		off    = "- {description: " + ours + ", matchDepNames: ['pkg:npm/**'], enabled: false}\n"
		on     = "- {description: b, matchDepNames: [pkg:npm/a], enabled: true}\n"
		silent = "- {description: d, matchDepNames: [pkg:npm/a], allowedVersions: '*'}\n"
	)

	for stated, want := range map[string]string{
		off: ours, off + on: "", on + off: ours, off + silent: ours, silent: "",
	} {
		p := parsed(t, "packageRules:\n"+stated)
		if got := p.For(&marker.Pin{Purl: "pkg:npm/a"}).Disabled; got != want {
			t.Errorf("Disabled = %q, want %q, by:\n%s", got, want, stated)
		}
	}
}

// A purl is a private module's by its path, whatever the case of either, and of no other
// type.
func TestPolicy_PrivatePackage(t *testing.T) {
	p := parsed(t, "env: {GOPRIVATE: 'example.com/Team'}")

	for purl, want := range map[string]bool{
		"pkg:golang/example.com/team":          true,
		"pkg:golang/example.com/team/lib#cmd":  true,
		"pkg:golang/example.com/team?type=a/b": true,
		"pkg:golang/example.com/teammate":      false,
		"pkg:npm/example.com/team":             false,
	} {
		if got := p.PrivatePackage(purl); got != want {
			t.Errorf("PrivatePackage(%s) = %t; want %t", purl, got, want)
		}
	}
}

// The last rule that names a pin's group says it, and null takes the pin out of any.
func TestFor_Group(t *testing.T) {
	const (
		family = "- {description: a, matchDepNames: ['pkg:npm/**'], groupName: family}\n"
		out    = "- {description: b, matchDepNames: [pkg:npm/a], groupName: null}\n"
		other  = "- {description: c, matchDepNames: [pkg:npm/a], groupName: other}\n"
		silent = "- {description: d, matchDepNames: [pkg:npm/a], allowedVersions: '*'}\n"
	)

	for stated, want := range map[string]string{
		family: "family", family + out: "", family + other: "other", family + out + other: "other",
		family + silent: "family", silent: "",
	} {
		p := parsed(t, "packageRules:\n"+stated)
		if got := p.For(&marker.Pin{Purl: "pkg:npm/a"}).Group; got != want {
			t.Errorf("Group = %q, want %q, by:\n%s", got, want, stated)
		}
	}
}
