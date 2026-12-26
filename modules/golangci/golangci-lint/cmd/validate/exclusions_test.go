// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// mnd is a linter with exclusions in the tests.
const mnd = "mnd"

// A pattern is taken apart where a group, or all of it, lists names, and
// nowhere else.
func TestAlternatives(t *testing.T) {
	const (
		plain  = `(^|/)a\.go$`
		second = `b[)]`
	)

	for _, c := range []struct {
		pattern string
		want    []string
	}{
		{``, []string{``}},
		{`^a\.go$`, []string{`^a\.go$`}},
		{plain, []string{plain}},
		{`(^|/)a/(b|c/d)\.go$`, []string{`(^|/)a/b\.go$`, `(^|/)a/c/d\.go$`}},
		{`a/(b|c/(d|e))\.go`, []string{`a/b\.go`, `a/c/d\.go`, `a/c/e\.go`}},
		{`(a|b)/(c|d)`, []string{`a/c`, `a/d`, `b/c`, `b/d`}},
		{`_test\.go$|(^|/)[a-z]+test/`, []string{`_test\.go$`, `(^|/)[a-z]+test/`}},
		{`(_test\.go$|/testdata/)`, []string{`_test\.go$`, `/testdata/`}},
		{`^|a`, []string{`^|a`}},
		{`^|(a|b)`, []string{`^|(a|b)`}},
		{`x(a|b){2}`, []string{`x(a|b){2}`}},
		{`x(a|b)+`, []string{`x(a|b)+`}},
		{`x(a|b)?`, []string{`x(a|b)?`}},
		{`(?i)a|b`, []string{`(?i)a|b`}},
		{`(?:a|b)`, []string{`(?:a|b)`}},
		{`\Q(a|b)\E`, []string{`\Q(a|b)\E`}},
		{`\(a|b\)`, []string{`\(a`, `b\)`}},
		{`[(|]a`, []string{`[(|]a`}},
		{`[]|]a`, []string{`[]|]a`}},
		{`[^]|]a`, []string{`[^]|]a`}},
		{`[[:alpha:]|]a`, []string{`[[:alpha:]|]a`}},
		{`[\]|]a`, []string{`[\]|]a`}},
		{`[(]a|b[)]`, []string{`[(]a`, second}},
		{`[](]a|b[)]`, []string{`[](]a`, second}},
		{`[^](]a|b[)]`, []string{`[^](]a`, second}},
		{`[[:alpha:](]a|b[)]`, []string{`[[:alpha:](]a`, second}},
	} {
		if diff := cmp.Diff(c.want, alternatives(c.pattern)); diff != "" {
			t.Errorf("alternatives(%q) (-want +got):\n%s", c.pattern, diff)
		}
	}
}

// FuzzAlternatives checks that the alternatives of a pattern match together
// what it matches, so counting them apart suppresses the same findings.
func FuzzAlternatives(f *testing.F) {
	for _, seed := range []string{
		`(^|/)a/(b|c/(d|e))\.go$`, `(_test\.go$|/testdata/)`, `(a|b)*c`, `a|(b|c)d|^`, `[]|](a|b)`,
	} {
		f.Add(seed, "x/a/b.go")
		f.Add(seed, "a/c/e.go")
		f.Add(seed, "bd")
	}

	f.Fuzz(func(t *testing.T, pattern, name string) {
		whole, err := regexp.Compile(pattern)
		if err != nil {
			return
		}

		apart := slices.ContainsFunc(alternatives(pattern), func(p string) bool {
			return regexp.MustCompile(p).MatchString(name)
		})

		if whole.MatchString(name) != apart {
			t.Errorf("%q matches %q: %t, but its alternatives %q: %t",
				pattern, name, !apart, alternatives(pattern), apart)
		}
	})
}

// The same configuration in each format golangci-lint reads. TOML's decoder
// tells no position.
const (
	yamlConfig = `version: "2"
linters:
  exclusions:
    generated: lax
    paths: [third_party]
    rules:
    - text: a "quoted" message
      path: (^|/)(a|b)\.go$
      linters:
      - errcheck
      - revive
    - path-except: ^(c|d)/
      source: ^//
    - linters:
      - godot
      - misspell
      text: x
run:
  tests: true
`
	tomlConfig = `version = "2"
[run]
tests = true
[linters.exclusions]
generated = "lax"
paths = ["third_party"]
[[linters.exclusions.rules]]
text = 'a "quoted" message'
path = '(^|/)(a|b)\.go$'
linters = ["errcheck", "revive"]
[[linters.exclusions.rules]]
path-except = '^(c|d)/'
source = '^//'
[[linters.exclusions.rules]]
linters = ["godot", "misspell"]
text = "x"
`
)

// Each exclusion is one linter and one alternative of a path, at the line that
// states it, and the configuration derived differs in its rules alone.
func TestExclusionsOf(t *testing.T) {
	const (
		message = `a "quoted" message`
		inA     = `(^|/)a\.go$`
		inB     = `(^|/)b\.go$`
	)

	rules := []exclusionRule{
		{Linters: []string{errcheck}, Path: inA, Text: message},
		{Linters: []string{"revive"}, Path: inA, Text: message},
		{Linters: []string{errcheck}, Path: inB, Text: message},
		{Linters: []string{"revive"}, Path: inB, Text: message},
		{PathExcept: "^(c|d)/", Source: "^//"},
		{Linters: []string{"godot"}, Text: "x"},
		{Linters: []string{"misspell"}, Text: "x"},
	}

	for _, c := range []struct {
		config, contents string
		lines            []int
	}{
		{"a/.golangci.yml", yamlConfig, []int{8, 8, 8, 8, 12, 15, 16}},
		{tomlName, tomlConfig, make([]int, len(rules))},
	} {
		found, derived, uncounted, err := exclusionsOf(c.config, []byte(c.contents))
		if err != nil {
			t.Fatal(err)
		}

		var (
			got   []exclusionRule
			lines []int
		)

		for _, e := range found {
			got = append(got, e.exclusionRule)
			lines = append(lines, e.line)
		}

		if diff := cmp.Diff(rules, got); diff != "" {
			t.Errorf("%s: exclusions (-want +got):\n%s", c.config, diff)
		}

		if diff := cmp.Diff(c.lines, lines); diff != "" {
			t.Errorf("%s: lines (-want +got):\n%s", c.config, diff)
		}

		if uncounted != 1 {
			t.Errorf("%s: %d entries not counted, want 1", c.config, uncounted)
		}

		stated, err := json.Marshal(rules)
		if err != nil {
			t.Fatal(err)
		}

		want := `{"linters":{"exclusions":{"generated":"lax","paths":["third_party"],"rules":` +
			string(stated) + `}},"run":{"tests":true},"version":"2"}`
		if diff := cmp.Diff(want, string(derived)); diff != "" {
			t.Errorf("%s: derived (-want +got):\n%s", c.config, diff)
		}
	}
}

// A configuration with no exclusions has none, and one this module cannot read
// in full is refused, rather than counted without what it did not read.
func TestExclusionsOfRefuses(t *testing.T) {
	found, _, _, err := exclusionsOf(rootConfig, []byte("version: \"2\"\n"))
	if err != nil || len(found) != 0 {
		t.Errorf("no exclusions: got %v and %v, want none", found, err)
	}

	const rules = "linters: {exclusions: {rules: ["

	for _, c := range []struct{ config, contents, want string }{
		{rootConfig, rules + "{text: a, severity: b}]}}", "rule 1: this module does not know"},
		{rootConfig, rules + "{text: a, path: b}, {text: 1}]}}", "rule 2: its condition text has"},
		{rootConfig, rules + "{text: a, linters: b}]}}", "its condition linters has"},
		{rootConfig, rules + "{text: a, linters: [1]}]}}", "its condition linters has"},
		{rootConfig, rules + "a]}}", "it is no table"},
		{rootConfig, "a: [", "read the configuration"},
		{".golangci.ini", "", "not .ini"},
	} {
		_, _, _, err := exclusionsOf(c.config, []byte(c.contents))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s %q: got %v, want an error with %q", c.config, c.contents, err, c.want)
		}
	}
}

// An exclusion's count is the one golangci-lint logs for it, and one it logs
// none for, or in other words than these, is an error, never a count of
// nothing.
//
// testdata/verbose.log is what the pinned golangci-lint, 2.16.0, logged with
// --verbose of three rules, without the lines on its cache, memory and time.
// Record it again when the pin moves.
func TestTally(t *testing.T) {
	recorded, err := os.ReadFile("testdata/verbose.log")
	if err != nil {
		t.Fatal(err)
	}

	verboseLog := string(recorded)
	exclusions := []exclusion{
		{Linters: []string{mnd}, Path: `(^|/)[ab]\.go$`, Text: `x"y`},
		{Linters: []string{"godot"}, PathExcept: "^c/", Source: "^//"},
		{Linters: []string{mnd}, Text: "^Magic number: "},
	}

	counts, err := tally(verboseLog, exclusions)
	if err != nil {
		t.Fatal(err)
	}

	for want, e := range exclusions {
		if got := counts[e.String()]; got != want {
			t.Errorf("%s: got %d, want %d", &e.exclusionRule, got, want)
		}
	}

	for name, log := range map[string]string{
		"no log":          "",
		"another rule":    strings.ReplaceAll(verboseLog, "godot", "gofmt"),
		"other words":     strings.ReplaceAll(verboseLog, "issues by rules", "findings by rules"),
		"no message":      strings.ReplaceAll(verboseLog, "msg=", "message="),
		"broken quoting":  strings.ReplaceAll(verboseLog, `\"`, `\q`),
		"too large count": strings.ReplaceAll(verboseLog, "Skipped 1", "Skipped 99999999999999999999"),
	} {
		if _, err := tally(log, exclusions); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

// An exclusion is unused when it suppressed nothing in every module, or when an
// earlier one is the same.
func TestUnused(t *testing.T) {
	of := func(text string, line int) exclusion {
		return exclusion{Text: text, line: line}
	}
	never, once, again := of("never", 1), of("once", 2), of("once", 3)

	got := unused([]exclusion{never, once, again}, []map[string]int{
		{never.String(): 0, once.String(): 0},
		{never.String(): 0, once.String(): 1},
	})

	if diff := cmp.Diff([]exclusion{never, again}, got, cmp.AllowUnexported(exclusion{})); diff != "" {
		t.Errorf("unused (-want +got):\n%s", diff)
	}
}
