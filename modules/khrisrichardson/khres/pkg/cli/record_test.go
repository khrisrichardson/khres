// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"strings"
	"testing"
)

// A record must name exactly one framework and one install form, in the shape
// the domain has: a flat record, or one with two forms, fails.
func TestRecordShape(t *testing.T) {
	const (
		cli     = "cli:\n  repo: github.com/example/widget\n  pkg: cmd/widget\n"
		release = "install:\n  release: {}\n"
	)
	for name, tc := range map[string]struct{ contents, want string }{
		"flat": {"repo: github.com/example/widget\nframework: cobra\n", "field repo not found"},
		"two frameworks": {
			cli + "framework:\n  cobra: {depth: 3}\n  flag: {}\n" + release, "framework sets",
		},
		"no install":    {cli + "framework:\n  cobra: {depth: 3}\n", "install sets"},
		"depth on flag": {cli + "framework:\n  flag: {depth: 3}\n" + release, "field depth not found"},
		"two installs": {
			cli + "framework:\n  flag: {}\n" + release + "  npm: {package: widget}\n", "install sets",
		},
		"npm extras": {
			cli + "framework:\n  flag: {}\ninstall:\n  npm: {package: widget, with: [x]}\n",
			"field with not found",
		},
	} {
		r, err := Parse(tc.contents)
		if err == nil {
			_, err = r.Framework.Name()
		}

		if err == nil {
			_, err = r.Install.Name()
		}

		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: got %v, want an error with %q", name, err, tc.want)
		}
	}
}

// A record is written in the workspace's YAML style: two spaces deep, with a
// sequence at its parent key's indentation.
func TestMarshalStyle(t *testing.T) {
	r := &Record{
		CLI:       CLI{Repo: "github.com/golang/tools", Pkg: "cmd/deadcode"},
		Framework: Framework{Flag: &FlagCLI{Args: []string{"-test", "./..."}}},
		Install:   Install{Release: &struct{}{}},
	}

	const want = "cli:\n  repo: github.com/golang/tools\n  pkg: cmd/deadcode\n" +
		"framework:\n  flag:\n    args:\n    - -test\n    - ./...\ninstall:\n  release: {}\n"
	if got, err := Marshal(r); err != nil || got != want {
		t.Errorf("Marshal = %q, %v; want %q", got, err, want)
	}
}

// widgetPackage is the npm package the tests record.
const widgetPackage = "@example/widget"

// widgetRepo is the repository of the CLI the tests record.
const widgetRepo = "github.com/example/widget"

// An npm install records its package alone, and is the install form it names.
func TestNpmRecord(t *testing.T) {
	r := &Record{
		CLI:       CLI{Repo: widgetRepo, Pkg: ".", Name: "widget"},
		Framework: Framework{Flag: &FlagCLI{}},
		Install:   Install{Npm: &NpmInstall{Package: widgetPackage}},
	}

	const want = "cli:\n  repo: github.com/example/widget\n  pkg: .\n  name: widget\n" +
		"framework:\n  flag: {}\ninstall:\n  npm:\n    package: '@example/widget'\n"

	got, err := Marshal(r)
	if err != nil || got != want {
		t.Fatalf("Marshal = %q, %v; want %q", got, err, want)
	}

	parsed, err := Parse(got)
	if err != nil {
		t.Fatal(err)
	}

	if name, err := parsed.Install.Name(); err != nil || name != InstallNpm {
		t.Errorf("Install.Name = %q, %v; want %q", name, err, InstallNpm)
	}

	if parsed.Install.Npm.Package != widgetPackage {
		t.Errorf("parsed package %q, want @example/widget", parsed.Install.Npm.Package)
	}
}

// NpmSetter names an npm package's page, scoped or not, the setter the npm/cli
// transformer claims.
func TestNpmSetter(t *testing.T) {
	for name, want := range map[string]string{
		"prettier":    "https://www.npmjs.com/package/prettier",
		widgetPackage: "https://www.npmjs.com/package/@example/widget",
	} {
		if got := NpmSetter(name); got != want {
			t.Errorf("NpmSetter(%q) = %q, want %q", name, got, want)
		}
	}
}

// A record names its CLI's source by how it installs the CLI.
func TestRecordSource(t *testing.T) {
	const repository = "pkg:github/example/widget"

	cli := CLI{Repo: widgetRepo, Pkg: "."}
	for _, c := range []struct {
		install Install
		want    string
	}{
		{Install{Wolfi: &WolfiInstall{Apk: "widget"}}, "pkg:apk/wolfi/widget"},
		{Install{Npm: &NpmInstall{Package: widgetPackage}}, "pkg:npm/%40example/widget"},
		{Install{Release: &struct{}{}}, repository},
		{Install{Source: &SourceInstall{Module: ".", Main: "."}}, repository},
	} {
		r := &Record{CLI: cli, Install: c.install}

		got, err := r.Source()
		if err != nil || got != c.want {
			t.Errorf("Source() of %+v = %q, %v; want %q", c.install, got, err, c.want)
		}
	}
}

// A record that sets no install form, or installs from a host purl has no
// type for, names no source.
func TestRecordSourceRefuses(t *testing.T) {
	for _, r := range []*Record{
		{CLI: CLI{Repo: widgetRepo}},
		{CLI: CLI{Repo: "gitlab.com/example/widget"}, Install: Install{Release: &struct{}{}}},
	} {
		if got, err := r.Source(); err == nil {
			t.Errorf("Source() of %+v = %q; want an error", r, got)
		}
	}
}

// A record's findings statuses must be told apart from clean and from each
// other, and a CLI silent when clean has none.
func TestFlagValid(t *testing.T) {
	const doc = "https://example.com/widget#exit-codes"

	cited := func(codes ...int) ExitCodes { return ExitCodes{Findings: codes, Documentation: doc} }
	for name, tc := range map[string]struct {
		flag FlagCLI
		ok   bool
	}{
		"none":           {FlagCLI{}, true},
		"one":            {FlagCLI{ExitCodes: cited(1)}, true},
		"two":            {FlagCLI{ExitCodes: cited(1, 3)}, true},
		"uncited":        {FlagCLI{ExitCodes: ExitCodes{Findings: []int{1}}}, false},
		"cited by http":  {FlagCLI{ExitCodes: ExitCodes{[]int{1}, "http://example.com"}}, false},
		"cited by path":  {FlagCLI{ExitCodes: ExitCodes{[]int{1}, "docs/usage.md"}}, false},
		"citation alone": {FlagCLI{ExitCodes: ExitCodes{Documentation: doc}}, false},
		"zero":           {FlagCLI{ExitCodes: cited(0)}, false},
		"negative":       {FlagCLI{ExitCodes: cited(-1)}, false},
		"too great":      {FlagCLI{ExitCodes: cited(256)}, false},
		"twice":          {FlagCLI{ExitCodes: cited(1, 1)}, false},
		"silent":         {FlagCLI{SilentWhenClean: true}, true},
		"silent and 1":   {FlagCLI{SilentWhenClean: true, ExitCodes: cited(1)}, false},
	} {
		if err := tc.flag.Valid(); (err == nil) != tc.ok {
			t.Errorf("%s: Valid() = %v, want ok %v", name, err, tc.ok)
		}
	}
}

// A record's findings statuses round-trip under exitCodes.findings.
func TestExitCodesRoundTrip(t *testing.T) {
	const contents = "cli:\n  repo: github.com/rhysd/actionlint\n  pkg: cmd/actionlint\n" +
		"framework:\n  flag:\n    exitCodes:\n      findings:\n      - 1\n" +
		"      documentation: https://example.com/widget#exit-codes\ninstall:\n  release: {}\n"

	r, err := Parse(contents)
	if err != nil {
		t.Fatal(err)
	}

	if got := r.Framework.Flag.ExitCodes.Findings; len(got) != 1 || got[0] != 1 {
		t.Errorf("findings = %v, want [1]", got)
	}

	if got, err := Marshal(r); err != nil || got != contents {
		t.Errorf("Marshal = %q, %v; want %q", got, err, contents)
	}
}
