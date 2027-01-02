// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package policy_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
)

const (
	// from starts a rule that names a registry.
	from = "packageRules:\n- description: why\n"

	npmTool     = "pkg:npm/tool"
	npmMirror   = "https://npm.example.com/mirror"
	crateMirror = "https://crates.example.com/index"
	apkMirror   = "http://127.0.0.1:3000/os"

	ofNpm    = "  matchDatasources: [npm]\n"
	ofCrates = "  matchDatasources: [crate]\n"
	ofApk    = "  matchDatasources: [apk]\n"

	atNpm    = "  registryUrls: ['" + npmMirror + "/']\n"
	atCrates = "  registryUrls: ['sparse+" + crateMirror + "/']\n"
	atApk    = "  registryUrls: ['" + apkMirror + "?arch=x86_64']\n"
)

// read returns the policy that contents state.
func read(t *testing.T, contents string) *policy.Policy {
	t.Helper()

	p, err := policy.Read(contents)
	if err != nil {
		t.Fatalf("Read(%q): %v", contents, err)
	}

	return p
}

// Each kind of package is read from the registry of its own kind that the last rule for it
// names. One whose purl names another registry is read there, unless that is stated to be a
// mirror of the public one.
func TestPolicy_RegistryFor(t *testing.T) {
	const (
		all = from + ofNpm + atNpm +
			"- description: why\n" + ofCrates + atCrates + "- description: why\n" + ofApk + atApk
		scoped = from + ofNpm + atNpm + "- description: a scope\n" + ofNpm +
			"  matchDepNames: ['pkg:npm/@team/**']\n  registryUrls: ['https://team.example.com']\n"
		aliases = "registryAliases: {own.example.com: registry.npmjs.org}\n"
		plain   = "- description: a range\n" + ofNpm + "  allowedVersions: '*'\n"
		own     = "?repository_url=https://own.example.com/npm"
	)

	for _, c := range []struct{ contents, purl, want string }{
		{all, npmTool, npmMirror},
		{all, "pkg:npm/%40team/tool", npmMirror},
		{all, "pkg:cargo/tool", crateMirror},
		{all, "pkg:apk/wolfi/git", apkMirror},
		{all, "pkg:github/team/tool", ""},
		{all, "pkg:golang/example.com/tool", ""},
		{all, "no purl", ""},
		{scoped, npmTool, npmMirror},
		{scoped, "pkg:npm/%40team/tool", "https://team.example.com"},
		{all + plain, npmTool, npmMirror},
		{all, npmTool + own, ""},
		{all, "pkg:npm/tool?download_url=https://own.example.com/tool.tgz", ""},
		{aliases + all, npmTool + own, npmMirror},
		{from + ofNpm + "  allowedVersions: '*'\n", npmTool, ""},
		{"", npmTool, ""},
	} {
		p := read(t, c.contents)
		if got, ok := p.RegistryFor(c.purl); got != c.want || ok != (c.want != "") {
			t.Errorf("RegistryFor(%s) = %q, %t; want %q by\n%s", c.purl, got, ok, c.want, c.contents)
		}

		if got, _ := policy.RegistryFor(policy.With(t.Context(), p), c.purl); got != c.want {
			t.Errorf("RegistryFor(%s) of a context = %q; want %q", c.purl, got, c.want)
		}
	}

	// A program that knows a second kind of this datasource wants the name, so others take it.
	named := read(t, from+ofApk+atApk+"  matchDepNames: ['pkg:apk/wolfi/**']\n")
	if got, _ := named.RegistryFor("pkg:apk/wolfi/git"); got != apkMirror {
		t.Errorf("RegistryFor by the name of every package = %q; want %q", got, apkMirror)
	}

	if got, ok := policy.RegistryFor(t.Context(), npmTool); ok {
		t.Errorf("RegistryFor of a context with no policy = %q", got)
	}
}

// A registry that a lookup could not read as the rule says is refused, and the error repeats
// no address, since one may hold a password.
func TestReadRegistries(t *testing.T) {
	const (
		login = "it has a user or a password"
		noOne = "wants one address"
		form  = "has no address of the form that "
		named = "  matchDepNames: [pkg:npm/tool]\n"
	)

	for contents, want := range map[string]string{
		ofNpm + "  registryUrls: ['https://reader:" + secret + "@npm.example.com']\n": login,
		ofNpm + "  registryUrls: ['https://" + secret + "@npm.example.com']\n":        login,
		ofCrates + "  registryUrls: ['sparse+https://" + secret + "@a.example']\n":    login,
		ofNpm + "  registryUrls: ['" + npmMirror + "?token=" + secret + "']\n":        form + "npm",
		ofNpm + "  registryUrls: ['npm.example.com/" + secret + "']\n":                form + "npm",
		ofNpm + "  registryUrls: ['https://{{" + secret + "}}.example.com']\n":        form + "npm",
		ofNpm + "  registryUrls: ['" + npmMirror + "/{{" + secret + "}}']\n":          form + "npm",
		ofNpm + "  registryUrls: ['https://${" + secret + "}.example.com']\n":         form + "npm",
		ofCrates + "  registryUrls: ['" + crateMirror + "']\n":                        form + "crate",
		ofCrates + "  registryUrls: ['sparse+" + secret + "']\n":                      form + "crate",
		ofApk + "  registryUrls: ['" + apkMirror + "']\n":                             form + "apk",
		ofApk + "  registryUrls: ['" + apkMirror + "?arch=aarch64']\n":                form + "apk",
		ofApk + "  registryUrls: ['" + apkMirror + "?branch=a&arch=x86_64']\n":        form + "apk",
		ofNpm + "  registryUrls: []\n":                                                noOne,
		ofNpm + "  registryUrls: ['" + npmMirror + "', '" + npmMirror + "']\n":        noOne,
		named + atNpm: "wants one of npm, crate, pypi, apk",
		"  matchDatasources: [npm, crate]\n" + atNpm:             "wants one of npm, crate, pypi, apk",
		"  matchDatasources: [docker]\n  allowedVersions: '*'\n": `"docker" is none of npm, crate, py`,
		ofNpm: "it states nothing",
		ofNpm + atNpm + "  matchFileNames: [a.yaml]\n":                        "leave matchFileNames out",
		ofNpm + atNpm + "  matchJsonata: [\"$now() < '2027-01-01'\"]\n":       "leave matchJsonata out",
		ofApk + atApk + "  matchDepNames: [pkg:apk/wolfi/git]\n":              "leave matchDepNames out",
		ofNpm + atNpm + "  matchDepNames: ['pkg:npm/a?repository_url=b.c']\n": "with no ?",
	} {
		_, err := policy.Read(from + contents)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Read(%q) = %v; want an error saying %q", contents, err, want)
		}

		if err != nil && strings.Contains(err.Error(), secret) {
			t.Errorf("Read(%q) = %v, which repeats what may be a password", contents, err)
		}
	}
}

// A registry for every package of its kind holds for what a lock has too, so it needs no pin.
// A name that is no pin's is as wrong there as in any rule, and so is a rule of a kind that
// nothing is pinned of that says something else.
func TestPolicy_Unmatched_Registries(t *testing.T) {
	pins := []marker.Pin{{File: "a.yaml", Purl: "pkg:cargo/tool", Version: "1.0.0"}}

	for contents, want := range map[string]bool{
		ofNpm + atNpm:                                               false,
		ofCrates + atCrates:                                         false,
		ofCrates + "  allowedVersions: '*'\n":                       false,
		ofNpm + "  allowedVersions: '*'\n":                          true,
		ofNpm + atNpm + "  matchDepNames: [pkg:npm/a]\n":            true,
		ofNpm + atNpm + "  matchDepNames: [pkg:cargo/tool]\n":       true,
		ofCrates + atCrates + "  matchDepNames: [pkg:cargo/tool]\n": false,
	} {
		if err := read(t, from+contents).Unmatched(slices.Clone(pins)); (err != nil) != want {
			t.Errorf("Unmatched of %q = %v; want an error: %t", contents, err, want)
		}
	}
}

// The registries that stand in for the public ones are named once each, in order.
func TestPolicy_Registries(t *testing.T) {
	rules := read(t, from+ofNpm+atNpm+"- description: why\n"+ofCrates+atCrates+
		"- description: a scope\n"+ofNpm+"  matchDepNames: ['pkg:npm/@team/**']\n"+atNpm+
		"- description: a range\n"+ofApk+"  allowedVersions: '*'\n")

	want := []string{"crate from " + crateMirror, "npm from " + npmMirror}
	if got := rules.Registries(); !slices.Equal(got, want) {
		t.Errorf("Registries = %q, want %q", got, want)
	}

	proxied := read(t, "env: {GOPROXY: 'https://proxy.golang.org,go.example.com/,direct'}\n")
	if got := proxied.Registries(); !slices.Equal(got, []string{"go from https://go.example.com"}) {
		t.Errorf("Registries of module proxies = %q, want the one that is not public", got)
	}

	if got := read(t, "").Registries(); got != nil {
		t.Errorf("Registries of no rules = %q, want none", got)
	}
}
