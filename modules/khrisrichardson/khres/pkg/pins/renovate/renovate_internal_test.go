// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package renovate

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/hosts"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
	pinsreport "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/report"
)

const (
	commit = "9c091bb21b7c1c1d1991bb908d89e4e9dddfe3e0"
	later  = "3d3c42e5aac5ba805825da76410c181273ba90b1"
	digest = "763e3a73a1a700fc729238c7220c78d7d31143fce53800f7345211edf8cc89d7"
	newest = "aa0a22f9626a3941060920711c583372393501bf7b69867a4c2d4b53cfd3fd91"
	// clean is the log of a run that did all it was asked.
	clean      = `{"msg":"Extracted"}` + "\n" + `{"msg":"Repository finished"}` + "\n"
	anyVersion = "packageRules:\n- description: any\n  matchDepNames: ['**']\n  allowedVersions: '*'\n"
	hono       = "pkg:npm/hono"
	forge      = "github.com"
	// tagged is the tag of commit, and patched the next patch of hono.
	tagged  = "v4.3.1"
	patched = "5.0.5"
)

// pinned returns the pin of value, marked with purl.
func pinned(t *testing.T, purl, value string) Pin {
	t.Helper()

	pins, err := marker.Read("a.yaml", "a: "+value+" # pin: "+purl+"\n")
	if err != nil || len(pins) != 1 {
		t.Fatalf("%d pins and %v, want one", len(pins), err)
	}

	return Pin{Pin: pins[0]}
}

// asking returns what is asked about pins under the policy rules.
func asking(t *testing.T, rules string, pins ...Pin) *Asked {
	t.Helper()

	p, err := policy.Read(rules)
	if err != nil {
		t.Fatal(err)
	}

	a, err := Ask(pins, p)
	if err != nil {
		t.Fatal(err)
	}

	return a
}

// answer returns Renovate's answer with these fields to each question of run, by its
// depType, beside what it was asked, which Renovate repeats.
func answer(t *testing.T, run *Run, fields map[string]string) Answer {
	t.Helper()

	var deps []map[string]any
	if err := json.Unmarshal([]byte(run.Packages), &deps); err != nil {
		t.Fatal(err)
	}

	for _, dep := range deps {
		named, _ := dep["depType"].(string)

		said := fields[named]
		if said == "" {
			continue
		}

		if err := json.Unmarshal([]byte(said), &dep); err != nil {
			t.Fatal(err)
		}
	}

	report, err := json.Marshal(map[string]any{"repositories": map[string]any{
		"local": map[string]any{"packageFiles": map[string]any{
			"jsonata": []any{map[string]any{"deps": deps}},
		}},
	}})
	if err != nil {
		t.Fatal(err)
	}

	return Answer{Report: string(report), Log: clean}
}

// TestAsk checks what Renovate is told of a pin of each kind.
func TestAsk(t *testing.T) {
	const ofRefs = `"datasource": "git-refs"`

	action := pinned(t, "pkg:github/actions/checkout", "actions/checkout@"+commit)
	action.Tag = tagged

	for name, c := range map[string]struct {
		pin              Pin
		registry         string
		packages, config []string
	}{
		"npm": {
			pin: pinned(t, "pkg:npm/%40dprint/toml", "0.11.3"), registry: "registry.npmjs.org",
			packages: []string{`"packageName": "@dprint/toml"`, `"datasource": "npm"`},
			config:   []string{`"allowedVersions": "/^0\\.11\\./"`, `"minimumReleaseAge": "3 days"`},
		},
		"a crate": {
			config: []string{`"minimumReleaseAgeBehaviour": "timestamp-required"`},
			pin:    pinned(t, "pkg:cargo/taplo-cli", "0.10.0"), registry: "crates.io",
			packages: []string{`"datasource": "crate"`},
		},
		"Wolfi package, whose build number is no patch": {
			pin: pinned(t, "pkg:apk/wolfi/git", "2.56.1-r4"), registry: "packages.wolfi.dev",
			packages: []string{`"packageName": "git"`, `"registryUrl": "https://packages.wolfi.dev`},
			config:   []string{`"allowedVersions": "/^2\\.56\\.1-r4$/"`},
		},
		"image, with no release time": {
			pin:      pinned(t, "pkg:oci/a?repository_url=ghcr.io/o/a", "v1.9.0@sha256:"+digest),
			registry: "ghcr.io",
			packages: []string{`"packageName": "ghcr.io/o/a"`, `"currentDigest": "sha256:` + digest},
			config: []string{
				`"minimumReleaseAgeBehaviour": "timestamp-optional"`, `"separateMultipleMinor": true`,
			},
		},
		"image at a floating tag": {
			pin:      pinned(t, "pkg:oci/a?repository_url=cgr.dev/a", "latest@sha256:"+digest),
			registry: "cgr.dev", packages: []string{`"currentValue": "latest"`},
		},
		"Git tag and its commit": {
			pin: pinned(t, "pkg:github/o/r", "v1.2.3@sha1:"+commit), registry: forge,
			packages: []string{`"datasource": "github-tags"`, `"currentDigest": "` + commit},
			config:   []string{`"minimumReleaseAgeBehaviour": "timestamp-required"`},
		},
		"Git branch and its commit": {
			pin: pinned(t, "pkg:github/o/r", "master@sha1:"+commit), registry: forge,
			packages: []string{ofRefs, `"packageName": "https://github.com/o/r"`},
		},
		"Git tag on another host, with no release time": {
			pin: pinned(t, "pkg:generic/r?vcs_url=git+https://git.example/o/r.git",
				"r-v1.2.3@sha1:"+commit),
			registry: "git.example",
			packages: []string{
				`"datasource": "git-tags"`, `"packageName": "https://git.example/o/r.git"`,
				`"versioning": "regex:^r-v(?`, `"currentDigest": "` + commit,
			},
			config: []string{
				`"allowedVersions": "/^r-v1\\.2\\./"`, `"minimumReleaseAgeBehaviour": "timestamp-optional"`,
			},
		},
		"Git tag on another host, with no commit": {
			pin: pinned(t, "pkg:bitbucket/o/r", "1.2.3"), registry: "bitbucket.org",
			packages: []string{`"datasource": "git-tags"`, `"packageName": "https://bitbucket.org/o/r"`},
		},
		"Git branch on another host": {
			pin:      pinned(t, "pkg:generic/r?vcs_url=git+https://git.example/o/r", "master@sha1:"+commit),
			registry: "git.example", packages: []string{ofRefs},
		},
		"commit of a branch its marker names, as a release's": {
			pin:      pinned(t, "pkg:github/o/r@tool-v1.2.3", "o/r/a@"+commit),
			registry: forge, packages: []string{
				ofRefs, `"currentValue": "tool-v1.2.3"`,
				`"currentDigest": "` + commit,
			},
		},
		"Action, by the tag of its commit": {
			pin: action, registry: forge,
			packages: []string{`"currentValue": "v4.3.1"`, `"currentDigest": "` + commit},
		},
		"archive with no registry": {
			pin: pinned(t, "pkg:generic/x.zip?download_url=https://example.com/latest/x.zip",
				"1.0.0@sha256:"+digest),
			registry: "example.com",
			packages: []string{
				`"datasource": "custom.newest"`, `"registryUrl": "https://example.com/latest/VERSION"`,
			},
			config: []string{`"format": "plain"`},
		},
		"file of one series of a repository's releases": {
			pin:      pinned(t, "pkg:github/o/r?file_name=b.zst", "bundle-v2.27.7@sha256:"+digest),
			registry: forge,
			packages: []string{`"datasource": "github-releases"`, `"versioning": "regex:^bundle-v(?`},
			config:   []string{`"allowedVersions": "/^bundle-v2\\.27\\./"`},
		},
	} {
		t.Run(name, func(t *testing.T) {
			a := asking(t, "", c.pin)
			if len(a.Runs) != 1 || a.Runs[0].Registry != c.registry {
				t.Fatalf("runs = %+v, want one of %s", a.Runs, c.registry)
			}

			run := plain(t, a.Runs[0])
			for _, want := range c.packages {
				if !strings.Contains(run.Packages, want) {
					t.Errorf("packages have no %s:\n%s", want, run.Packages)
				}
			}

			for _, want := range c.config {
				if !strings.Contains(run.Config, want) {
					t.Errorf("the configuration has no %s:\n%s", want, run.Config)
				}
			}
		})
	}
}

// TestAsk_NpmRegistries checks that an npm package of another registry is asked about there
// when there is a token for it, and nowhere, for a reason, when there is none.
func TestAsk_NpmRegistries(t *testing.T) {
	const team, other = "https://npm.example/team", "https://npm.example/other"

	of := func(registry, token string) Pin {
		p := pinned(t, "pkg:npm/%40o/a?repository_url="+registry, "1.0.0")
		p.Registry = token

		return p
	}

	unread := of("https://b.example", "")
	unread.Untold = errors.New("the .npmrc names a variable")

	a := asking(t, anyVersion, of(team, team), of(team, team), of(other, other),
		of("https://a.example", ""), unread, pinned(t, hono, "5.0.4"))

	got := map[string][]string{}
	for i := range a.Runs {
		got[a.Runs[i].Registry] = a.NpmRegistries(a.Runs[i].Registry)
	}

	want := map[string][]string{
		"npm.example": {team, other}, hosts.Npm: {"https://" + hosts.Npm},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("asked %v, want %v", got, want)
	}

	for _, says := range []string{
		`"registryUrl": "` + team + `"`, `"registryUrl": "` + other + `"`, `"packageName": "@o/a"`,
	} {
		if !strings.Contains(a.Runs[0].Packages, says) {
			t.Errorf("the packages have no %s:\n%s", says, a.Runs[0].Packages)
		}
	}

	found, _ := a.Found(map[string]Answer{})
	for i, why := range map[int]string{
		3: "it is from https://a.example, and only npm's own registry is asked without a token",
		4: "the .npmrc names a variable",
	} {
		if !strings.HasPrefix(found[i].Why, why) {
			t.Errorf("found %+v, want it not looked up for %q", found[i], why)
		}
	}
}

// TestAsk_Untold checks that a pin whose repository can't be asked says why, whatever it pins
// there, and is in no question.
func TestAsk_Untold(t *testing.T) {
	const why = "the login given for it was refused"

	pins := []Pin{
		pinned(t, "pkg:generic/r?vcs_url=git+https://git.example/o/r", tagged),
		pinned(t, "pkg:github/o/r", tagged), pinned(t, "pkg:github/o/r", "main@sha1:"+commit),
		pinned(t, "pkg:bitbucket/o/r", tagged),
	}
	for i := range pins {
		pins[i].Untold = errors.New(why)
	}

	a := asking(t, anyVersion, pins...)
	if len(a.Runs) > 0 {
		t.Errorf("asked %+v, want nothing", a.Runs)
	}

	found, _ := a.Found(nil)
	for i := range found {
		if found[i].State != pinsreport.Unreadable || found[i].Why != why {
			t.Errorf("%s: found %+v, want it unreadable for %q", pins[i].Purl, found[i], why)
		}
	}
}

// TestAsk_Branch checks that no range is asked about for a branch, whatever its name.
func TestAsk_Branch(t *testing.T) {
	run := asking(t, "", pinned(t, "pkg:github/o/r@tool-v1.2.3", "o/r/a@"+commit)).Runs[0]
	if n := strings.Count(run.Packages, "depName"); n != 1 {
		t.Errorf("%d questions, want one", n)
	}
}

// plain returns run with the characters that JSON escapes for HTML as they are.
func plain(t *testing.T, run Run) Run {
	t.Helper()

	html := strings.NewReplacer(`\u003c`, "<", `\u003e`, ">", `\u0026`, "&")
	run.Config, run.Packages = html.Replace(run.Config), html.Replace(run.Packages)

	return run
}

// TestAsk_Policy checks that a pin the policy lets move anywhere is asked about once, and
// that one it narrows is asked about without the range too.
func TestAsk_Policy(t *testing.T) {
	const below = "packageRules:\n- description: two\n  matchDepNames: ['" + hono + "']\n" +
		"  allowedVersions: '< 6.0.0'\n  ignoreUnstable: false\n  minimumReleaseAge: 7 days\n"

	for name, c := range map[string]struct {
		rules     string
		questions int
		wants     []string
	}{
		"any":     {rules: anyVersion, questions: 1},
		"nothing": {questions: 2, wants: []string{`"allowedVersions": "/^5\\.0\\./"`}},
		"a range": {rules: below, questions: 2, wants: []string{
			`"allowedVersions": "< 6.0.0"`, `"ignoreUnstable": false`, `"minimumReleaseAge": "7 days"`,
		}},
		"no age, which is three days": {rules: anyVersion, questions: 1, wants: []string{
			`"minimumReleaseAge": "3 days"`,
		}},
		"the workspace's age": {
			rules: "minimumReleaseAge: 14 days\n" + anyVersion, questions: 1,
			wants: []string{`"minimumReleaseAge": "14 days"`},
		},
		"a rule's age over the workspace's": {
			rules: "minimumReleaseAge: 14 days\n" + below, questions: 2,
			wants: []string{`"minimumReleaseAge": "7 days"`},
		},
	} {
		t.Run(name, func(t *testing.T) {
			run := plain(t, asking(t, c.rules, pinned(t, hono, "5.0.4")).Runs[0])
			if n := strings.Count(run.Packages, "depName"); n != c.questions {
				t.Errorf("%d questions, want %d", n, c.questions)
			}

			if n := strings.Count(run.Config, "allowedVersions"); n != c.questions-1 {
				t.Errorf("%d questions have a range, want %d", n, c.questions-1)
			}

			for _, want := range c.wants {
				if !strings.Contains(run.Config, want) {
					t.Errorf("the configuration has no %s:\n%s", want, run.Config)
				}
			}
		})
	}
}

// TestAsked_Found checks what each answer of Renovate's says of a pin.
func TestAsked_Found(t *testing.T) {
	const (
		patch = `{"updates":[{"newValue":"5.0.5","releaseTimestamp":"2026-12-20T00:00:00Z",` +
			`"pendingVersions":["5.0.6"]}]}`
		next  = "6.1.0"
		major = `{"updates":[{"newValue":"` + next + `"}]}`
		young = `{"updates":[{"newValue":"5.0.5","releaseTimestamp":"2026-12-20T00:00:00Z",` +
			`"pendingChecks":true}]}`
		dateless = `{"updates":[{"newValue":"5.0.5","pendingChecks":true}]}`
		none     = `{"warnings":[{"message":"no-result"}]}`
	)

	for name, c := range map[string]struct {
		rules, value   string
		within, beyond string
		state          pinsreport.State
		to, why        string
		// waits is the version named beside the one the pin moves to, or waits for.
		waits string
	}{
		"current": {rules: anyVersion, state: pinsreport.Current},
		"moves":   {rules: anyVersion, within: patch, state: pinsreport.Moves, to: patched},
		"a patch, and a major too": {
			within: patch, beyond: major, state: pinsreport.Moves, to: patched, waits: next,
		},
		"a patch too young, and a major too": {
			within: young, beyond: major,
			state: pinsreport.Held, to: patched, why: "too recently", waits: next,
		},
		"a patch, and nothing beyond it": {
			within: patch, beyond: patch, state: pinsreport.Moves, to: patched,
		},
		"a patch, and what is beyond it unknown": {
			within: patch, beyond: none, why: "holds back",
		},
		"only a major, held": {
			beyond: major, state: pinsreport.Held, to: next, why: "allows only patches",
		},
		"too young": {
			rules:  anyVersion,
			within: young,
			state:  pinsreport.Held, to: patched, why: "too recently",
		},
		"with no date where others have one": {
			rules: anyVersion, within: dateless,
			state: pinsreport.Held, to: patched, why: "no release date",
		},
		"not looked up": {
			rules: anyVersion, within: none, why: "no-result",
		},
		"held back unknown": {beyond: none, why: "holds back"},
		"skipped": {
			rules: anyVersion, within: `{"skipReason":"invalid-value"}`, why: "invalid-value",
		},
		"on GitHub with no token": {
			rules: anyVersion, within: `{"skipReason":"github-token-required"}`, why: "only with a token",
		},
		"read at another version": {
			rules: anyVersion, within: `{"currentValue":"5.0.3"}`, why: `"5.0.3"`,
		},
		"two versions": {
			rules: anyVersion, within: `{"updates":[{"newValue":"5.0.5"},{"newValue":"6.1.0"}]}`,
			why: "2 versions",
		},
	} {
		t.Run(name, func(t *testing.T) {
			a := asking(t, c.rules, pinned(t, hono, "5.0.4"))
			run := &a.Runs[0]

			found, problems := a.Found(map[string]Answer{
				run.Registry: answer(t, run, map[string]string{within(0): c.within, beyond(0): c.beyond}),
			})
			if len(problems) > 0 {
				t.Errorf("problems = %v, want none", problems)
			}

			f := &found[0]
			if f.State != c.state || f.To.Version != c.to || !strings.Contains(f.Why, c.why) {
				t.Errorf("found %+v, want state %d, to %q, for %q", f, c.state, c.to, c.why)
			}

			switch {
			case c.waits == "" && f.Waits != nil:
				t.Errorf("waits for %+v, want nothing", f.Waits)
			case c.waits != "" && (f.Waits == nil || f.Waits.To.Version != c.waits ||
				!strings.Contains(f.Waits.Why, "allows only patches")):
				t.Errorf("waits for %+v, want %s by the policy", f.Waits, c.waits)
			}

			if name == "moves" && f.Newer != "5.0.6" {
				t.Errorf("newer = %q, want the version passed over", f.Newer)
			}
		})
	}
}

// TestSeries checks that a tag is ordered among those of its own series, whatever its name
// holds, and moves to patches of it by default.
func TestSeries(t *testing.T) {
	for tag, c := range map[string]struct{ versioning, allowed string }{
		"v1.2.3":              {"", `/^v1\.2\./`},
		"1.2.3":               {"", `/^1\.2\./`},
		"tools/v1.2.3":        {"regex:^tools/v(?", `/^tools/v1\.2\./`},
		"k8s/v1.2.3":          {"regex:^k8s/v(?", `/^k8s/v1\.2\./`},
		"modules/oci2/v1.2.3": {"regex:^modules/oci2/v(?", `/^modules/oci2/v1\.2\./`},
		"k3s-1.2.3":           {"regex:^k3s-(?", `/^k3s-1\.2\./`},
		"1.2.3.4":             {"", `/^1\.2\./`},
		"v4":                  {"", `/^v4$/`},
	} {
		if got := versioningOf(tag); !strings.HasPrefix(got, c.versioning) ||
			(got == "") != (c.versioning == "") {
			t.Errorf("versioning of %s = %q, want %q", tag, got, c.versioning)
		}

		p := pinned(t, "pkg:github/o/r", tag)
		if got := allowed(&p, &source{value: tag}, &policy.Update{}); got != c.allowed {
			t.Errorf("allowed of %s = %s, want %s", tag, got, c.allowed)
		}
	}
}

// TestAsked_Found_Undated checks that a pin waits for a version whose source gives no date,
// and is named, unless the policy says that it may move without one. An image waits for
// apply to read its build date.
func TestAsked_Found_Undated(t *testing.T) {
	const (
		option = "  minimumReleaseAgeBehaviour: "
		branch = `{"updates":[{"newValue":"master","newDigest":"` + later + `"}]}`
		next   = `{"updates":[{"newValue":"1.0.1"}]}`
		noAge  = "no release date"

		// The one version newer than a pin, which waits since Renovate finds no date of it.
		waits = `{"updates":[{"newValue":"1.0.1","pendingChecks":true}]}`

		branches, archives, builds = "branch", "archive", "image"
		// Kinds of registry that TestMain registers: one never gives dates, and one may not.
		never, some = "kind without dates", "kind with a version without one"
	)

	of := map[string]Pin{
		branches: pinned(t, "pkg:github/o/r", "master@sha1:"+commit),
		archives: pinned(t, "pkg:generic/x.zip?download_url=https://example.com/latest/x.zip",
			"1.0.0@sha256:"+digest),
		builds: pinned(t, "pkg:oci/a?repository_url=ghcr.io/o/a", "1.0.0@sha256:"+digest),
		never:  pinned(t, "pkg:gem/tool", "1.0.0"),
		some:   pinned(t, "pkg:pypi/tool", "1.0.0"),
	}

	for name, c := range map[string]struct {
		pin, rules, within, beyond string
		state                      pinsreport.State
		why                        string
	}{
		branches:           {branches, anyVersion, branch, "", pinsreport.Held, noAge},
		"branch, no rule":  {branches, "", branch, "", pinsreport.Held, noAge},
		archives:           {archives, anyVersion, next, "", pinsreport.Held, noAge},
		"archive, no rule": {archives, "", next, next, pinsreport.Held, noAge},
		"archive the policy keeps out": {
			archives, "", "", next, pinsreport.Held, "allows only patches",
		},
		"branch that may": {
			branches, anyVersion + option + policy.DateOptional + "\n", branch, "", pinsreport.Moves, "",
		},
		"archive that may": {
			archives, anyVersion + option + policy.DateOptional + "\n", next, "", pinsreport.Moves, "",
		},
		"archive that must not": {
			archives, anyVersion + option + policy.DateRequired + "\n", next, "", pinsreport.Held, noAge,
		},
		"archive with no age to wait for": {
			archives, anyVersion + "  minimumReleaseAge: 0 days\n", next, "", pinsreport.Moves, "",
		},
		builds: {builds, anyVersion, next, "", pinsreport.Moves, ""},
		never:  {never, anyVersion, next, "", pinsreport.Held, noAge},
		never + " that may": {
			never, anyVersion + option + policy.DateOptional + "\n", next, "", pinsreport.Moves, "",
		},
		some: {some, anyVersion, waits, "", pinsreport.Held, noAge},
	} {
		a := asking(t, c.rules, of[c.pin])
		run := &a.Runs[0]

		found, problems := a.Found(map[string]Answer{
			run.Registry: answer(t, run, map[string]string{within(0): c.within, beyond(0): c.beyond}),
		})

		f := &found[0]
		if f.State != c.state || !strings.Contains(f.Why, c.why) || (c.why == "") != (f.Why == "") ||
			len(problems) > 0 {
			t.Errorf("%s: found %+v, problems %v; want state %d, for %q", name, f, problems, c.state,
				c.why)
		}

		if f.To == f.Pin {
			t.Errorf("%s: the version it waits for, or moves to, is not named: %+v", name, f)
		}

		// What a known vulnerability is fixed by does not wait, so it is among these.
		if waits := c.why == noAge; waits != slices.Contains(f.Young, f.To) {
			t.Errorf("%s: young = %+v, want what it waits for: %v", name, f.Young, waits)
		}

		// Nobody is asked for the date of a version whose registry dates the others.
		if waits := c.why == noAge && c.pin != some; waits != f.Undated {
			t.Errorf("%s: undated = %v, want %v", name, f.Undated, waits)
		}
	}
}

// TestAsked_Found_Young checks which versions wait for their age alone: not one the policy
// keeps the pin from too.
func TestAsked_Found_Young(t *testing.T) {
	const waiting = `{"updates":[{"newValue":"5.0.5","pendingChecks":true}]}`

	for name, c := range map[string]struct {
		rules, within, beyond string
		want                  []string
	}{
		"passed over": {
			anyVersion, `{"updates":[{"newValue":"5.0.5","pendingVersions":["5.0.6","5.0.7"]}]}`, "",
			[]string{"5.0.6", "5.0.7"},
		},
		"every one":                {anyVersion, waiting, "", []string{patched}},
		"a patch":                  {"", waiting, waiting, []string{patched}},
		"one the policy keeps out": {"", "", waiting, nil},
	} {
		a := asking(t, c.rules, pinned(t, hono, "5.0.4"))
		run := &a.Runs[0]

		found, _ := a.Found(map[string]Answer{
			run.Registry: answer(t, run, map[string]string{within(0): c.within, beyond(0): c.beyond}),
		})

		got := make([]string, 0, len(found[0].Young))
		for i := range found[0].Young {
			got = append(got, found[0].Young[i].Version)
		}

		if !slices.Equal(got, c.want) {
			t.Errorf("%s: young = %v, want %v", name, got, c.want)
		}
	}
}

// TestAsked_Found_Digest checks that a version moves with what fixes its content.
func TestAsked_Found_Digest(t *testing.T) {
	action := pinned(t, "pkg:github/actions/checkout", "actions/checkout@"+commit)
	action.Tag = tagged

	for name, c := range map[string]struct {
		pin      Pin
		says, to string
	}{
		"image": {
			pin:  pinned(t, "pkg:oci/a?repository_url=ghcr.io/o/a", "v1.9.0@sha256:"+digest),
			says: `{"newValue":"v1.9.1","newDigest":"sha256:` + newest + `"}`,
			to:   "v1.9.1@sha256:" + newest,
		},
		"floating tag": {
			pin:  pinned(t, "pkg:oci/a?repository_url=cgr.dev/a", "latest@sha256:"+digest),
			says: `{"newValue":"latest","newDigest":"sha256:` + newest + `"}`,
			to:   "latest@sha256:" + newest,
		},
		"Git tag": {
			pin:  pinned(t, "pkg:github/o/r", "v1.2.3@sha1:"+commit),
			says: `{"newValue":"v1.2.4","newDigest":"` + later + `"}`, to: "v1.2.4@sha1:" + later,
		},
		"Action": {pin: action, says: `{"newValue":"v5.0.0","newDigest":"` + later + `"}`, to: later},
		"npm package, whose hash the pin has no place for": {
			pin:  pinned(t, hono, "5.0.4"),
			says: `{"newValue":"5.0.5","newDigest":"sha512-abc"}`, to: patched,
		},
	} {
		t.Run(name, func(t *testing.T) {
			a := asking(t, anyVersion, c.pin)
			run := &a.Runs[0]

			found, _ := a.Found(map[string]Answer{run.Registry: answer(t, run,
				map[string]string{within(0): `{"updates":[` + c.says + `]}`})})
			if got := found[0].To.Value(); found[0].State != pinsreport.Moves || got != c.to {
				t.Errorf("found %+v, to %s, want %s", found[0], got, c.to)
			}
		})
	}
}

// TestAsked_Found_Refused checks that a registry that refuses costs its own pins and no
// others, whatever it answered before, and that no pin is left out.
func TestAsked_Found_Refused(t *testing.T) {
	const (
		stopped = `{"msg":"Repository finished","result":"external-host-error","exitCode":7}`
		// A Git repository that is not read by https has no lookup.
		noRegistry = "give its purl a vcs_url"
		// Nor has a package of another registry, whose name may be another's in public.
		ownRegistry = "it is from https://npm.example"
	)

	pins := []Pin{
		pinned(t, hono, "5.0.4"),
		pinned(t, "pkg:cargo/taplo-cli", "0.10.0"),
		pinned(t, "pkg:oci/a?repository_url=ghcr.io/o/a", "v1.9.0@sha256:"+digest),
		pinned(t, "pkg:apk/wolfi/git", "2.56.1-r4"),
		pinned(t, "pkg:generic/tool?download_url=https://example.com/latest/tool.zip", "1.0.0"),
		{Pin: pinned(t, "pkg:github/o/r", "v1.2.3").Pin, Follows: "dagger.toml"},
		pinned(t, "pkg:github/actions/checkout", "actions/checkout@"+commit),
		{
			Pin:    pinned(t, "pkg:github/actions/checkout", "actions/checkout@"+later).Pin,
			Untold: errors.New("the repository could not be read"),
		},
		{Module: "example.com/team/lib", Elsewhere: "it is private"},
		pinned(t, "pkg:generic/r?vcs_url=git%2Bssh://git@git.example/o/r", tagged+"@sha1:"+commit),
		pinned(t, "pkg:npm/internal-tool?repository_url=https://npm.example", "1.0.0"),
		pinned(t, "pkg:cargo/internal-tool?download_url=https://npm.example/x", "1.0.0"),
	}
	a := asking(t, anyVersion, pins...)

	answers := map[string]Answer{}

	for i := range a.Runs {
		run := &a.Runs[i]
		if strings.Contains(run.Config+run.Packages, "example.com/team") ||
			strings.Contains(run.Packages, "internal-tool") {
			t.Errorf("%s is asked about a pin that is not of it", run.Registry)
		}

		of := answer(t, run, nil)

		switch run.Registry {
		case "ghcr.io", "crates.io":
			of.Log = stopped
		case "packages.wolfi.dev":
			of.Log = "{}"
		}

		answers[run.Registry] = of
	}

	found, _ := a.Found(answers)

	for i, want := range []struct {
		state pinsreport.State
		why   string
	}{
		{state: pinsreport.Current},
		{why: "external-host-error"},
		{why: "external-host-error"},
		{why: "does not say that it finished"},
		{why: noRegistry},
		{state: pinsreport.Follows, why: "dagger.toml"},
		{why: "no tag"},
		{why: "could not be read"},
		{state: pinsreport.Skipped, why: "it is private"},
		{why: noRegistry},
		{why: ownRegistry},
		{why: ownRegistry},
	} {
		if f := &found[i]; f.State != want.state || !strings.Contains(f.Why, want.why) {
			t.Errorf("%s: found %+v, want state %d for %q", pins[i].Purl, f, want.state, want.why)
		}
	}

	delete(answers, "registry.npmjs.org")

	if found, _ := a.Found(answers); found[0].State != pinsreport.Unreadable {
		t.Errorf("a registry nobody asked: found %+v, want it unreadable", found[0])
	}
}

// asRenovate answers run as Renovate 45.44.5 does. It asks the host of each package in
// turn, and stops at the first that refuses, with no answer about any package. refusing
// has the hosts that do, each with the number of requests it answers before.
func asRenovate(t *testing.T, run *Run, refusing map[string]int) Answer {
	t.Helper()

	var packages []asked
	if err := json.Unmarshal([]byte(run.Packages), &packages); err != nil {
		t.Fatal(err)
	}

	servers := map[string]string{"npm": "registry.npmjs.org", "crate": "index.crates.io"}
	requests := map[string]int{}

	for i := range packages {
		p := &packages[i]

		host := servers[p.Datasource]
		if host == "" {
			host, _, _ = strings.Cut(p.PackageName, "/")
		}

		if answers, refuses := refusing[host]; refuses && requests[host] == answers {
			return Answer{Report: `{"problems":[],"repositories":{}}`, Log: `{"level":40,` +
				`"err":{"message":"Request failed with status code 429 (Too Many Requests): GET https://` +
				host + `/x"},"msg":"Host error"}` + "\n" + `{"level":30,"result":"external-host-error",` +
				`"exitCode":7,"msg":"Repository finished"}` + "\n"}
		}

		requests[host]++
	}

	const newer = `{"updates":[{"newValue":"` + patched + `"}]}`

	fields := map[string]string{}
	for i := range packages {
		fields[packages[i].DepType] = newer
	}

	return answer(t, run, fields)
}

// TestAsked_Found_TooManyRequests checks that a registry over its limit costs each of its
// own pins, which say so, and that every other pin is judged as when none refuses.
func TestAsked_Found_TooManyRequests(t *testing.T) {
	const crates, images, npm = "index.crates.io", "one.example", "registry.npmjs.org"

	pins := []Pin{
		pinned(t, hono, "5.0.4"),
		pinned(t, "pkg:npm/vitest", "5.0.4"),
		pinned(t, "pkg:cargo/dprint", "5.0.4"),
		pinned(t, "pkg:oci/a?repository_url=one.example/o/a", "5.0.4"),
		pinned(t, "pkg:oci/b?repository_url=one.example/o/b", "5.0.4"),
		pinned(t, "pkg:oci/a?repository_url=two.example/o/a", "5.0.4"),
	}
	servers := []string{npm, npm, crates, images, images, "two.example"}

	a := asking(t, "packageRules: []\n", pins...)
	found := func(refusing map[string]int) []pinsreport.Found {
		answers := map[string]Answer{}
		for i := range a.Runs {
			answers[a.Runs[i].Registry] = asRenovate(t, &a.Runs[i], refusing)
		}

		found, problems := a.Found(answers)
		if len(problems) > 0 {
			t.Errorf("problems = %q, want none", problems)
		}

		return found
	}
	usual := found(nil)

	for name, refusing := range map[string]map[string]int{
		"none":                       {},
		"one":                        {images: 0},
		"two at once":                {npm: 0, crates: 0},
		"one, after a few answers":   {npm: 3},
		"one of images, after a few": {images: 2},
	} {
		t.Run(name, func(t *testing.T) {
			for i, f := range found(refusing) {
				if _, refuses := refusing[servers[i]]; !refuses {
					if f.State != pinsreport.Moves || !reflect.DeepEqual(f, usual[i]) {
						t.Errorf("%s: found %+v, want %+v as usual", pins[i].Purl, f, usual[i])
					}

					continue
				}

				if f.State != pinsreport.Unreadable || !strings.Contains(f.Why, "429") ||
					!strings.Contains(f.Why, servers[i]) {
					t.Errorf("%s: found %+v, want it unreadable for status 429 of %s", pins[i].Purl, f,
						servers[i])
				}
			}
		})
	}
}

// TestAsked_Found_MovedTag checks that a pin of a tag that names another commit now says
// so, beside whichever versions are newer.
func TestAsked_Found_MovedTag(t *testing.T) {
	const (
		// Renovate 45.44.5 offers the tag's commit after the versions newer than it.
		moved = `{"newValue":"` + tagged + `","newDigest":"` + later + `"}`
		next  = `{"newValue":"v4.3.2","newDigest":"` + later + `"}`
		third = `{"newValue":"v4.3.3","newDigest":"` + later + `"}`
	)

	for name, c := range map[string]struct{ updates, why string }{
		"a moved tag":      {next + "," + moved, tagged + " now names commit " + later},
		"two new versions": {next + "," + third, "offered 2 versions"},
	} {
		t.Run(name, func(t *testing.T) {
			a := asking(t, anyVersion, pinned(t, "pkg:github/o/r", tagged+"@sha1:"+commit))
			run := &a.Runs[0]

			found, _ := a.Found(map[string]Answer{run.Registry: answer(t, run, map[string]string{
				within(0): `{"updates":[` + c.updates + `]}`,
			})})
			if f := &found[0]; f.State != pinsreport.Unreadable || !strings.Contains(f.Why, c.why) {
				t.Errorf("found %+v, want it unreadable for %q", f, c.why)
			}
		})
	}
}

// TestAsked_Found_Doubtful checks that no pin is current by the word of a Renovate that
// failed, though its log says that it finished, or that left no report.
func TestAsked_Found_Doubtful(t *testing.T) {
	a := asking(t, anyVersion, pinned(t, hono, "5.0.4"))
	run := &a.Runs[0]
	good := answer(t, run, nil)

	for name, c := range map[string]struct {
		answer Answer
		state  pinsreport.State
		why    string
	}{
		"all is well": {answer: good, state: pinsreport.Current},
		"an error about no package": {
			answer: Answer{Report: good.Report, Log: clean, ExitCode: 1}, why: "exited with code 1",
		},
		"killed after an error about one": {
			answer: Answer{
				Report: good.Report, Log: `{"msg":"` + crashed + `"}` + "\n" + clean, ExitCode: 137,
			},
			why: "exited with code 137",
		},
		"an empty report": {answer: Answer{Log: clean}, why: "read its report"},
		"no report": {
			answer: Answer{Log: clean, Err: errors.New("no such file")}, why: "no such file",
		},
	} {
		t.Run(name, func(t *testing.T) {
			found, _ := a.Found(map[string]Answer{run.Registry: c.answer})
			if f := &found[0]; f.State != c.state || !strings.Contains(f.Why, c.why) {
				t.Errorf("found %+v, want state %d for %q", f, c.state, c.why)
			}
		})
	}
}

// TestAsked_Found_RefusedPackage checks that a package that a registry refuses says so with the
// status, by the request for that package and not by another's.
func TestAsked_Found_RefusedPackage(t *testing.T) {
	const (
		at = "https://registry.npmjs.org/"
		// Renovate 45.44.5 says it so, and escapes the slash of a scope alone.
		refused = `{"level":30,"msg":"GET ` + at + `%s = (code=ERR_NON_2XX_3XX_RESPONSE, ` +
			`statusCode=%d retryCount=0, duration=28)"}` + "\n"
		noResult = `{"warnings":[{"message":"Failed to look up npm package: no-result"}]}`
	)

	a := asking(t, anyVersion, pinned(t, "pkg:npm/first", "5.0.4"),
		pinned(t, "pkg:npm/%40team/tool", "5.0.4"))
	run := &a.Runs[0]

	of := answer(t, run, map[string]string{within(0): noResult, within(1): noResult})
	of.Log = fmt.Sprintf(refused, "first", http.StatusNotFound) +
		fmt.Sprintf(refused, "@team%2Ftool", http.StatusUnauthorized) + of.Log

	found, _ := a.Found(map[string]Answer{run.Registry: of})

	for i, want := range []string{
		"no-result: GET " + at + "first was answered with status 404",
		"no-result: GET " + at + "@team%2Ftool was answered with status 401",
	} {
		if f := &found[i]; f.State != pinsreport.Unreadable || !strings.HasSuffix(f.Why, want) {
			t.Errorf("found %+v, want it unreadable for %q", f, want)
		}
	}
}

// TestAsked_Found_Certificate checks that a pin whose registry has a certificate that is
// refused says so, with what is wrong with it and the server that has it, and that Renovate is
// told to log it.
func TestAsked_Found_Certificate(t *testing.T) {
	const (
		noResult = `{"warnings":[{"message":"Failed to look up docker package a: no-result"}]}`
		unknown  = "is of an authority that is not trusted"
	)

	a := asking(t, anyVersion, pinned(t, "pkg:oci/a?repository_url=r.example:5000/o/a", "1.0.0"))
	run := &a.Runs[0]

	for code, want := range map[string]string{
		"UNABLE_TO_VERIFY_LEAF_SIGNATURE":   unknown,
		"UNABLE_TO_GET_ISSUER_CERT_LOCALLY": unknown,
		"DEPTH_ZERO_SELF_SIGNED_CERT":       unknown,
		"SELF_SIGNED_CERT_IN_CHAIN":         unknown,
		"ERR_TLS_CERT_ALTNAME_INVALID":      "is for another name",
		"CERT_HAS_EXPIRED":                  "has expired",
		"CERT_NOT_YET_VALID":                "is not valid yet",
		"CERT_REVOKED":                      "is refused",
		"INVALID_CA":                        "is refused",
		"ECONNREFUSED":                      "",
	} {
		// Renovate 45.44.5 says it so.
		message := "GET https://tokens.example/token?service=r = (code=" + code +
			", statusCode=-1 retryCount=0, duration=28)"

		of := answer(t, run, map[string]string{within(0): noResult})
		of.Log = `{"level":30,"msg":"` + message + `"}` + "\n" + of.Log

		found, _ := a.Found(map[string]Answer{run.Registry: of})

		says := "no-result"
		if want != "" {
			says = "no-result: the first request to its registry that failed: GET " +
				"https://tokens.example/token?service=r: the certificate of the server that " +
				"answered " + want + " (" + code + ")"
		}

		if f := &found[0]; f.State != pinsreport.Unreadable || !strings.HasSuffix(f.Why, says) {
			t.Errorf("%s: found %+v, want it unreadable for %q", code, f, says)
		}

		var config configuration
		if err := json.Unmarshal([]byte(run.Config), &config); err != nil {
			t.Fatal(err)
		}

		if logged := slices.ContainsFunc(config.LogLevelRemap, func(l logLevel) bool {
			return regexp.MustCompile(strings.Trim(l.MatchMessage, "/")).MatchString(message)
		}); logged != (want != "") {
			t.Errorf("%s: Renovate is told to log it: %t", code, logged)
		}
	}
}

// TestAsked_Registries checks that each registry is named, with whether it has images, and
// that neither a Git server is nor what a pin that is not looked up names.
func TestAsked_Registries(t *testing.T) {
	skipped := pinned(t, "pkg:oci/a?repository_url=skipped.example/a", "1.0.0")
	skipped.Elsewhere = "something else moves it"

	tool := pinned(t, "pkg:npm/tool?repository_url=https://both.example", "1.0.0")
	tool.Registry = "https://both.example"

	a := asking(t, anyVersion,
		pinned(t, "pkg:oci/a?repository_url=both.example/a", "1.0.0"), tool,
		pinned(t, "pkg:generic/t?vcs_url=git+https://git.example/o/t", "v1.4.0"),
		pinned(t, "pkg:generic/t?vcs_url=git+https://git.example/o/u", "main@sha1:"+commit),
		pinned(t, hono, "5.0.4"), skipped)

	want := map[string]bool{"both.example": true, hosts.Npm: false}
	if got := a.Registries(); !maps.Equal(got, want) {
		t.Errorf("Registries = %v, want %v", got, want)
	}
}

// TestAsked_Found_NoResult checks that a pin of a host whose refusal does not stop
// Renovate says what the host answered, and that the host's other pins are judged.
func TestAsked_Found_NoResult(t *testing.T) {
	const (
		// These are lines of Renovate 45.44.5, each at the level its configuration here gives.
		api = `{"level":30,"msg":"POST https://api.github.com/graphql = ` +
			`(code=ERR_NON_2XX_3XX_RESPONSE, statusCode=429 retryCount=0, duration=28)"}` + "\n"
		git = `{"level":50,"packageName":"https://github.com/o/main","err":{"message":"fatal: ` +
			`unable to access 'https://github.com/o/main/': The requested URL returned error: 429\n"},` +
			`"msg":"lookupUpdates error"}` + "\n"
		noResult = `{"warnings":[{"message":"Failed to look up github-tags package o/r: no-result"}]}`
	)

	a := asking(t, anyVersion, pinned(t, "pkg:github/o/r", tagged),
		pinned(t, "pkg:github/o/main", "main@sha1:"+commit), pinned(t, "pkg:github/o/s", tagged))
	run := &a.Runs[0]

	of := answer(t, run, map[string]string{
		within(0): noResult, within(1): `{"skipReason":"internal-error","updates":[{}]}`,
	})
	of.Log, of.ExitCode = api+git+of.Log, 1

	found, _ := a.Found(map[string]Answer{run.Registry: of})

	for i, want := range []string{
		"no-result: the first request to its registry that failed: " +
			"POST https://api.github.com/graphql was answered with status 429",
		"internal-error: fatal: unable to access 'https://github.com/o/main/': " +
			"The requested URL returned error: 429",
	} {
		if f := &found[i]; f.State != pinsreport.Unreadable || !strings.HasSuffix(f.Why, want) {
			t.Errorf("found %+v, want it unreadable for %q", f, want)
		}
	}

	if found[2].State != pinsreport.Current {
		t.Errorf("found %+v, want the pin that was answered current", found[2])
	}

	if !strings.Contains(run.Config, `"matchMessage": "/\\bstatusCode=[45]\\d\\d\\b/"`) {
		t.Errorf("Renovate is not told to log what a host refuses:\n%s", run.Config)
	}
}

// TestAsked_Found_Problems checks that what went wrong in a run is passed on, but for the
// notices of a registry that gives no release times and of a host at an internal address.
func TestAsked_Found_Problems(t *testing.T) {
	a := asking(t, anyVersion, pinned(t, hono, "5.0.4"))
	of := answer(t, &a.Runs[0], nil)
	of.Report = strings.TrimSuffix(of.Report, "}") + `,"problems":[{"msg":"` + undated +
		`, proceeding"},{"msg":"` + internal + `, which"},` +
		`{"msg":"lookup failure","err":{"message":"timed out"}}]}`

	_, problems := a.Found(map[string]Answer{a.Runs[0].Registry: of})
	if len(problems) != 1 || problems[0] != "registry.npmjs.org: lookup failure: timed out" {
		t.Errorf("problems = %q, want the failure alone", problems)
	}
}

// TestAsked_InternalHosts checks that each host at an internal address is named once, with the
// registry whose lookup asked it, and no other line of the log is.
func TestAsked_InternalHosts(t *testing.T) {
	a := asking(t, anyVersion, pinned(t, hono, "5.0.4"),
		pinned(t, "pkg:oci/a?repository_url=ghcr.io/o/a", "v1.0.0"))

	first, second := a.Runs[0].Registry, a.Runs[1].Registry

	said := func(host string) string {
		return `{"hostname":"` + host + `","msg":"` + internal + `, which"}` + "\n"
	}

	got := a.InternalHosts(map[string]Answer{
		first: {Log: said("ten.example") + said("ten.example") + said("") +
			`{"hostname":"other.example","msg":"asked"}` + "\nnot JSON\n"},
		second: {Log: clean},
	})

	want := []string{
		first + " led to ten.example", first + " led to a host with no name",
	}
	if !slices.Equal(got, want) {
		t.Errorf("InternalHosts = %q, want %q", got, want)
	}
}

// TestTagOf checks that a commit is found by the tag of its whole version.
func TestTagOf(t *testing.T) {
	tags := map[string]string{"v4": commit, tagged: commit, "v5": later, "main-1": later}

	if tag := TagOf(tags, commit); tag != tagged {
		t.Errorf("tag = %q, want v4.3.1", tag)
	}

	if tag := TagOf(tags, later); tag != "" {
		t.Errorf("tag = %q, want none of a whole version", tag)
	}
}

// TestAsked_Found_Older checks that an image, whose age only apply can tell, is offered the
// older versions too, and that one Renovate knows to be too new is only named.
func TestAsked_Found_Older(t *testing.T) {
	image := pinned(t, "pkg:oci/a?repository_url=ghcr.io/o/a", "v1.0.0@sha256:"+digest)
	tool := pinned(t, "pkg:npm/dprint", "0.66.3")

	const (
		first   = `{"newValue": "v1.1.0", "newDigest": "sha256:1"}`
		second  = `{"newValue": "v1.2.0", "newDigest": "sha256:2"}`
		waiting = `{"newValue": "v1.3.0", "newDigest": "sha256:3", "pendingChecks": true}`
	)

	for name, c := range map[string]struct {
		pin     Pin
		updates string
		state   pinsreport.State
		to      string
		older   []string
		newer   string
	}{
		"two": {
			image, first + "," + second, pinsreport.Moves, "v1.2.0", []string{"v1.1.0"}, "",
		},
		"the newest waits": {
			image, first + "," + second + "," + waiting, pinsreport.Moves, "v1.2.0",
			[]string{"v1.1.0"},
			"v1.3.0",
		},
		"all wait": {image, waiting, pinsreport.Held, "v1.3.0", nil, ""},
		"no image": {tool, first + "," + second, pinsreport.Unreadable, "", nil, ""},
	} {
		t.Run(name, func(t *testing.T) {
			a := asking(t, anyVersion, c.pin)
			run := &a.Runs[0]

			found, _ := a.Found(map[string]Answer{run.Registry: answer(t, run, map[string]string{
				within(0): `{"updates": [` + c.updates + `]}`,
			})})

			older := make([]string, len(found[0].Older))
			for i := range found[0].Older {
				older[i] = found[0].Older[i].Version
			}

			if f := &found[0]; f.State != c.state || f.To.Version != c.to || f.Newer != c.newer ||
				!slices.Equal(older, c.older) {
				t.Errorf("found %+v", f)
			}
		})
	}
}

// TestPatchVersioning checks which tags are patches of the series a tag is one of.
func TestPatchVersioning(t *testing.T) {
	for tag, c := range map[string]struct {
		// patch is a tag of the series, and others are not.
		patch  string
		others []string
	}{
		"v1.2.3": {
			"v1.2.10", []string{"1.2.4", "v1.4.0", "v1x2.4", "v1.2.4-rc.1", "v1.2.4.1"},
		},
		"1.2.3": {"1.2.10", []string{"v1.2.4", "11.2.4", "1.2.4-alpine"}},
		"1.2.3-alpine3.20": {
			"1.2.4-alpine3.20", []string{"1.2.4", "1.2.4-alpine3x20", "1.2.4-alpine3.21"},
		},
		"tool.x-v1.2.3_a.b": {
			"tool.x-v1.2.4_a.b", []string{"toolyx-v1.2.4_a.b", "tool.x-v1.2.4_acb"},
		},
		"1.2.3.4": {},
		"v1.2":    {},
		"latest":  {},
	} {
		got := patchVersioning(tag)
		if c.patch == "" {
			if got != "" {
				t.Errorf("the versioning of %s is %s, want none", tag, got)
			}

			continue
		}

		pattern, ok := strings.CutPrefix(got, "regex:")
		if !ok {
			t.Errorf("the versioning of %s is %q, want a pattern", tag, got)

			continue
		}

		of := regexp.MustCompile(pattern)
		if !of.MatchString(tag) || !of.MatchString(c.patch) {
			t.Errorf("%s: %s leaves out %s or %s", tag, pattern, tag, c.patch)
		}

		for _, other := range c.others {
			if of.MatchString(other) {
				t.Errorf("%s: %s matches %s", tag, pattern, other)
			}
		}
	}
}

// TestAsk_Patches checks that Renovate is asked for every patch of an image that may move
// to patches only, and of no other pin.
func TestAsk_Patches(t *testing.T) {
	const patches = `"versioning": "regex:^v1\\.0\\.(?<minor>\\d+)$"`

	image := pinned(t, "pkg:oci/a?repository_url=ghcr.io/o/a", "v1.0.0")

	for name, c := range map[string]struct {
		rules string
		pin   Pin
		want  int
	}{
		"an image":              {pin: image, want: 1},
		"an image of any kind":  {rules: anyVersion, pin: image},
		"an image with a range": {rules: strings.Replace(anyVersion, "'*'", "~1.0", 1), pin: image},
		"an npm package":        {pin: pinned(t, hono, "v1.0.0")},
	} {
		t.Run(name, func(t *testing.T) {
			run := plain(t, asking(t, cmp.Or(c.rules, "packageRules: []\n"), c.pin).Runs[0])

			// What is newer than the patches is asked for in the usual order.
			within, _, _ := strings.Cut(run.Packages, "newer than")
			if n := strings.Count(run.Packages, "versioning"); n != c.want ||
				strings.Contains(within, patches) != (c.want == 1) {
				t.Errorf("%d versionings, want %d, of the patches:\n%s", n, c.want, run.Packages)
			}
		})
	}
}

// TestAsked_Found_Module checks which versions a requirement of a go.mod may move to: only
// ones Go lists, so none of another major version nor one its authors withdrew, whatever
// the policy allows.
func TestAsked_Found_Module(t *testing.T) {
	const (
		module = "github.com/Example/Tool"
		narrow = "packageRules:\n- description: x\n  matchDepNames: ['pkg:golang/**']\n" +
			"  allowedVersions: '>= 0.1.0 < 2.0.0'\n"
		one, two, patch, minor = "v1.2.0", "v2.0.0", "v1.2.1", "v1.4.0"
		// still allows one alone.
		still = `/^(?:v1\\.2\\.0)$/`
	)

	offer := func(version string) string { return `{"updates": [{"newValue": "` + version + `"}]}` }

	for name, c := range map[string]struct {
		rules, version          string
		newer                   []string
		allowed, within, beyond string
		state                   pinsreport.State
		to, why                 string
	}{
		"any": {
			anyVersion, "v0.9.0",
			[]string{one},
			`/^(?:v0\\.9\\.0|v1\\.2\\.0)$/`, offer(one), "",
			pinsreport.Moves, one, "",
		},
		"a new major": {
			anyVersion, one, nil, still, "", offer(two),
			pinsreport.Held, two, anotherModule,
		},
		"withdrawn": {
			anyVersion, "v0.38.0", nil, `/^(?:v0\\.38\\.0)$/`, "", offer("v1.5.2"),
			pinsreport.Held, "v1.5.2", unlisted,
		},
		"no modules": {
			anyVersion, "v28.0.0+incompatible",
			[]string{"v29.0.0+incompatible"},
			`/^(?:v28\\.0\\.0\\+incompatible|v29\\.0\\.0\\+incompatible)$/`,
			offer("v29.0.0+incompatible"), "", pinsreport.Moves, "v29.0.0+incompatible", "",
		},
		"no rule": {
			"", one,
			[]string{patch, minor},
			`/^(?:v1\\.2\\.0|v1\\.2\\.1)$/`, "", offer(minor),
			pinsreport.Held, minor, kept(""),
		},
		"a wide range": {
			narrow, one, nil, still, "", offer(two),
			pinsreport.Held, two, anotherModule,
		},
		"a wide range, withdrawn": {
			narrow, one, nil, still, "", offer(patch),
			pinsreport.Held, patch, unlisted,
		},
		"a range, its newest withdrawn": {
			narrow, one,
			[]string{patch, two},
			`/^(?:v1\\.2\\.0|v1\\.2\\.1)$/`, offer(patch), offer(minor),
			pinsreport.Moves, patch, "",
		},
		"current": {
			anyVersion, one, nil, still, "", "", pinsreport.Current, "", "",
		},
	} {
		t.Run(name, func(t *testing.T) {
			pin := Pin{
				Module: module, Newer: c.newer,
				Within: slices.DeleteFunc(slices.Clone(c.newer), func(v string) bool { return v == two }),
				File:   "a/go.mod", Purl: "pkg:golang/github.com/example/tool", Version: c.version,
			}
			a := asking(t, c.rules, pin)
			run := plain(t, a.Runs[0])

			if !strings.Contains(run.Packages, `"packageName": "`+module+`"`) ||
				!strings.Contains(run.Config, `"allowedVersions": "`+c.allowed+`"`) {
				t.Errorf("asked %s\n%s", run.Packages, run.Config)
			}

			found, _ := a.Found(map[string]Answer{a.Runs[0].Registry: answer(t, &a.Runs[0],
				map[string]string{within(0): c.within, beyond(0): c.beyond})})

			f := &found[0]
			if f.State != c.state || f.To.Version != c.to || f.Why != c.why {
				t.Errorf("found %+v; want %d to %q since %q", f, c.state, c.to, c.why)
			}
		})
	}
}

// The Go modules are the run of the first module proxy that the policy names, which may ask
// each other one too, and of the public one when it names none. No other run asks them.
func TestAsked_Hosts(t *testing.T) {
	const (
		public = "proxy.golang.org"
		first  = "go.example.com"
		second = "127.0.0.1:3000"
		crates = "crates.io"
	)

	for proxies, want := range map[string][]string{
		"": {public},
		"https://go.example.com/mirror|http://127.0.0.1:3000,direct": {first, second},
		"direct,https://" + first:                                    {"direct"},
		"off":                                                        {"off"},
	} {
		asked := asking(t, "env: {GOPROXY: '"+proxies+"'}",
			Pin{Module: "example.com/m", Pin: pinned(t, "pkg:golang/example.com/m", "v1.0.0").Pin},
			pinned(t, "pkg:cargo/widget", "1.0.0"))

		runs := map[string]bool{}
		for i := range asked.Runs {
			runs[asked.Runs[i].Registry] = true
		}

		if len(runs) != 2 || !runs[want[0]] || !runs[crates] {
			t.Errorf("with GOPROXY %q the runs are of %v; want %s and %s", proxies, runs, want[0], crates)
		}

		for _, host := range want {
			if images, named := asked.Registries()[host]; !named || images {
				t.Errorf("with GOPROXY %q, %s is a registry: %t, with images: %t", proxies, host, named, images)
			}
		}

		if got := asked.Hosts(want[0]); !slices.Equal(got, want) {
			t.Errorf("with GOPROXY %q the Go modules' run may ask %v; want %v", proxies, got, want)
		}

		if got := asked.Hosts(crates); !slices.Equal(got, []string{crates}) {
			t.Errorf("with GOPROXY %q the crates' run may ask %v; want %s alone", proxies, got, crates)
		}
	}
}

// A package is asked about at the registry that the policy names, in a run that may ask none
// of the public hosts of its kind, and a pin's own registry counts before that.
func TestAsk_Registries(t *testing.T) {
	const (
		rules = `packageRules:
- {description: a, matchDatasources: [npm], registryUrls: ['https://npm.example/m/']}
- {description: b, matchDatasources: [crate], registryUrls: ['sparse+https://crates.example/i/']}
- description: c
  matchDatasources: [apk]
  matchDepNames: ['pkg:apk/wolfi/**']
  registryUrls: ['https://apk.example/os?arch=x86_64']
`
		team = "https://team.example/npm"
	)

	own := pinned(t, "pkg:npm/%40o/a?repository_url="+team, "1.0.0")
	own.Registry = team

	pins := []Pin{
		pinned(t, "pkg:npm/%40o/a", "1.0.0"), pinned(t, "pkg:cargo/widget", "1.0.0"),
		pinned(t, "pkg:apk/wolfi/git", "2.50.0-r0"), own, pinned(t, "pkg:cargo/gadget", "1.0.0"),
	}

	type question struct {
		datasource, name, url string
		barred                []string
	}

	want := map[string]question{
		"npm.example":  {npm, "@o/a", "https://npm.example/m", []string{hosts.Npm}},
		"team.example": {npm, "@o/a", team, nil},
		"crates.example": {
			"crate", "widget", "sparse+https://crates.example/i/",
			marker.PublicHosts("pkg:cargo/widget"),
		},
		"apk.example": {
			"apk", "git", "https://apk.example/os?arch=x86_64",
			marker.PublicHosts("pkg:apk/wolfi/git"),
		},
	}

	got := map[string]question{}
	a := asking(t, rules, pins...)

	for i := range a.Runs {
		var (
			packages []asked
			config   configuration
		)

		run := &a.Runs[i]
		if err := errors.Join(json.Unmarshal([]byte(run.Packages), &packages),
			json.Unmarshal([]byte(run.Config), &config)); err != nil {
			t.Fatal(err)
		}

		q := question{packages[0].Datasource, packages[0].PackageName, packages[0].RegistryURL, nil}

		for _, rule := range config.HostRules {
			if rule.Enabled {
				t.Errorf("%s: %+v bars nothing", run.Registry, rule)
			}

			q.barred = append(q.barred,
				strings.TrimSuffix(strings.TrimPrefix(rule.MatchHost, "https://"), "/"))
		}

		got[run.Registry] = q
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("asked %+v; want %+v", got, want)
	}

	if got := a.NpmRegistries("npm.example"); len(got) != 1 || got[0] != "https://npm.example/m" {
		t.Errorf("the registries that a token may be of = %v", got)
	}
}
