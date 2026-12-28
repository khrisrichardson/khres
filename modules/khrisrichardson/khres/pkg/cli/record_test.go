// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package cli_test

import (
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"
)

// A record must name exactly one framework and one install form, in the shape
// the domain has: a flat record, or one with two forms, fails.
func TestRecordShape(t *testing.T) {
	const (
		tool    = "cli:\n  repo: github.com/example/widget\n  pkg: cmd/widget\n"
		release = "install:\n  release: {}\n"
	)
	for name, tc := range map[string]struct{ contents, want string }{
		"flat": {"repo: github.com/example/widget\nframework: cobra\n", "field repo not found"},
		"two frameworks": {
			tool + "framework:\n  cobra: {depth: 3}\n  flag: {}\n" + release, "framework sets",
		},
		"no install":    {tool + "framework:\n  cobra: {depth: 3}\n", "install sets"},
		"depth on flag": {tool + "framework:\n  flag: {depth: 3}\n" + release, "field depth not found"},
		"two installs": {
			tool + "framework:\n  flag: {}\n" + release + "  npm: {package: widget}\n", "install sets",
		},
		"npm extras": {
			tool + "framework:\n  flag: {}\ninstall:\n  npm: {package: widget, with: [x]}\n",
			"field with not found",
		},
	} {
		r, err := cli.Parse(tc.contents)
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
	r := &cli.Record{
		CLI:       cli.CLI{Repo: "github.com/golang/tools", Pkg: "cmd/deadcode"},
		Framework: cli.Framework{Flag: &cli.FlagCLI{Args: []string{"-test", "./..."}}},
		Install:   cli.Install{Release: &struct{}{}},
	}

	const want = "cli:\n  repo: github.com/golang/tools\n  pkg: cmd/deadcode\n" +
		"framework:\n  flag:\n    args:\n    - -test\n    - ./...\ninstall:\n  release: {}\n"
	if got, err := cli.Marshal(r); err != nil || got != want {
		t.Errorf("Marshal = %q, %v; want %q", got, err, want)
	}
}

// widgetPackage is the npm package the tests record.
const widgetPackage = "@example/widget"

// widgetRepo is the repository of the CLI the tests record.
const widgetRepo = "github.com/example/widget"

// An npm install records its package alone, and is the install form it names.
func TestNpmRecord(t *testing.T) {
	r := &cli.Record{
		CLI:       cli.CLI{Repo: widgetRepo, Pkg: ".", Name: "widget"},
		Framework: cli.Framework{Flag: &cli.FlagCLI{}},
		Install:   cli.Install{Npm: &cli.NpmInstall{Package: widgetPackage}},
	}

	const want = "cli:\n  repo: github.com/example/widget\n  pkg: .\n  name: widget\n" +
		"framework:\n  flag: {}\ninstall:\n  npm:\n    package: '@example/widget'\n"

	got, err := cli.Marshal(r)
	if err != nil || got != want {
		t.Fatalf("Marshal = %q, %v; want %q", got, err, want)
	}

	parsed, err := cli.Parse(got)
	if err != nil {
		t.Fatal(err)
	}

	if name, err := parsed.Install.Name(); err != nil || name != cli.InstallNpm {
		t.Errorf("Install.Name = %q, %v; want %q", name, err, cli.InstallNpm)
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
		if got := cli.NpmSetter(name); got != want {
			t.Errorf("NpmSetter(%q) = %q, want %q", name, got, want)
		}
	}
}

// A record's findings statuses must be told apart from clean and from each
// other, and a CLI silent when clean has none.
func TestFlagValid(t *testing.T) {
	const doc = "https://example.com/widget#exit-codes"

	cited := func(
		codes ...int,
	) cli.ExitCodes {
		return cli.ExitCodes{Findings: codes, Documentation: doc}
	}
	listed := func(prefix, reason string) []cli.HarmlessLine {
		return []cli.HarmlessLine{{Prefix: prefix, Reason: reason}}
	}

	for name, tc := range map[string]struct {
		flag cli.FlagCLI
		ok   bool
	}{
		"none":           {cli.FlagCLI{}, true},
		"one":            {cli.FlagCLI{ExitCodes: cited(1)}, true},
		"two":            {cli.FlagCLI{ExitCodes: cited(1, 3)}, true},
		"uncited":        {cli.FlagCLI{ExitCodes: cli.ExitCodes{Findings: []int{1}}}, false},
		"cited by http":  {cli.FlagCLI{ExitCodes: cli.ExitCodes{[]int{1}, "http://example.com"}}, false},
		"cited by path":  {cli.FlagCLI{ExitCodes: cli.ExitCodes{[]int{1}, "docs/usage.md"}}, false},
		"citation alone": {cli.FlagCLI{ExitCodes: cli.ExitCodes{Documentation: doc}}, false},
		"zero":           {cli.FlagCLI{ExitCodes: cited(0)}, false},
		"negative":       {cli.FlagCLI{ExitCodes: cited(-1)}, false},
		"too great":      {cli.FlagCLI{ExitCodes: cited(256)}, false},
		"twice":          {cli.FlagCLI{ExitCodes: cited(1, 1)}, false},
		"silent":         {cli.FlagCLI{SilentWhenClean: true}, true},
		"silent and 1":   {cli.FlagCLI{SilentWhenClean: true, ExitCodes: cited(1)}, false},
		"harmless":       {cli.FlagCLI{SilentWhenClean: true, Harmless: listed("note: ", "why")}, true},
		"not silent":     {cli.FlagCLI{Harmless: listed("note: ", "why")}, false},
		"every line":     {cli.FlagCLI{SilentWhenClean: true, Harmless: listed("", "why")}, false},
		"no reason":      {cli.FlagCLI{SilentWhenClean: true, Harmless: listed("note: ", "")}, false},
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

	r, err := cli.Parse(contents)
	if err != nil {
		t.Fatal(err)
	}

	if got := r.Framework.Flag.ExitCodes.Findings; len(got) != 1 || got[0] != 1 {
		t.Errorf("findings = %v, want [1]", got)
	}

	if got, err := cli.Marshal(r); err != nil || got != contents {
		t.Errorf("Marshal = %q, %v; want %q", got, err, contents)
	}
}
