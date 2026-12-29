// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package updates

import (
	"errors"
	"fmt"
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"

	"dagger/transform/marked"
)

const (
	widget = "https://www.npmjs.com/package/widget"
	other  = "https://www.npmjs.com/package/other"
	next   = "https://github.com/example/tool.git?next"
	// written is the package of the pin that a file of the workspace writes.
	written = "pkg:oci/engine?repository_url=registry.dagger.io/engine"

	aFile, bFile, toolFile = "a/env.yaml", "b/env.yaml", "c/tool.yaml"

	latest = "latest"
	// belowTwo is a range that a rule states.
	belowTwo = "< 2.0.0"
	// notARule is a policy with an option that is not a rule's.
	notARule = "enabled: true\n"
)

var digest = strings.Repeat("0", 64)

// files hold two pins of one npm package, a pin whose Transformer is explicit, and one
// written from a file.
var files = tree.Files{
	aFile: pin("A", "pkg:npm/widget", widget) + pin("B", "pkg:npm/other", other),
	bFile: pin("A", "pkg:npm/widget", widget) + pin("C", "pkg:github/example/tool", next) +
		"D: registry.dagger.io/engine:v1@sha256:" + digest + " # pin: " + written +
		" # kpt-set: registry.dagger.io/engine:${dagger.toml}@${dagger.toml@digest}\n",
}

// pin returns the line of an env.yaml that pins purl by setter.
func pin(key, purl, setter string) string {
	return key + ": 1.0.0 # pin: " + purl + " # kpt-set: ${" + setter + "}\n"
}

// rulesOf returns the rules of the policy whose packageRules are listed.
func rulesOf(t *testing.T, listed ...string) (string, error) {
	t.Helper()

	pins, err := marked.Read(t.Context(), files)
	if err != nil {
		t.Fatal(err)
	}

	var contents strings.Builder

	contents.WriteString("packageRules:\n")

	for _, rule := range listed {
		contents.WriteString("- {description: why, " + rule + "}\n")
	}

	p, err := policy.Read(contents.String())
	if err != nil {
		t.Fatal(err)
	}

	required := []marker.Pin{{File: "go.mod", Purl: "pkg:golang/example.com/b"}}

	return Of(p, passes, pins, required, []string{next}, func(days int) (string, error) {
		if days == 0 {
			return "", errors.New("no such day")
		}

		return fmt.Sprintf("%d days ago", days), nil
	})
}

// Each setter gets the rule of its pins, patches only where none states a range, and one
// whose Transformer is explicit gets none, though a pattern may cover it.
func TestOf(t *testing.T) {
	const every = `matchDepNames: ["pkg:*/**"], allowedVersions: "*"`

	for name, c := range map[string]struct {
		listed []string
		want   string
	}{
		"no rule": {
			nil, `{"` + other + `":{"allowedVersions":"~1.0.0"},"` + widget +
				`":{"allowedVersions":"~1.0.0"}}`,
		},
		"an age alone": {
			[]string{"matchDepNames: [pkg:npm/other], minimumReleaseAge: 7 days"},
			`{"` + other + `":{"allowedVersions":"~1.0.0","releasedBefore":"7 days ago"},"` +
				widget + `":{"allowedVersions":"~1.0.0"}}`,
		},
		"a requirement of a go.mod": {
			[]string{`matchDepNames: ["pkg:golang/**"], allowedVersions: "*"`},
			`{"` + other + `":{"allowedVersions":"~1.0.0"},"` + widget +
				`":{"allowedVersions":"~1.0.0"}}`,
		},
		"one pin": {
			[]string{`matchDepNames: [pkg:npm/other], allowedVersions: "< 2.0.0"`},
			`{"` + other + `":{"allowedVersions":"\u003c 2.0.0"},"` + widget +
				`":{"allowedVersions":"~1.0.0"}}`,
		},
		"every kind, and one of its own": {
			[]string{
				every,
				"matchDepNames: [pkg:npm/other], ignoreUnstable: false, minimumReleaseAge: 7 days",
			},
			`{"` + other + `":{"allowedVersions":"*","preReleases":true,` +
				`"releasedBefore":"7 days ago"},"` + widget + `":{"allowedVersions":"*"}}`,
		},
	} {
		if got, err := rulesOf(t, c.listed...); err != nil || got != c.want {
			t.Errorf("%s: %s, %v; want %s", name, got, err, c.want)
		}
	}
}

// A rule with nothing to move fails, as does one that tells two pins of one source
// apart, which names both files and both rules.
func TestOfRefuses(t *testing.T) {
	for name, c := range map[string]struct {
		rule string
		want []string
	}{
		"a misspelled name": {
			`matchDepNames: [pkg:npm/wigdet], allowedVersions: "*"`,
			[]string{File + `: packageRules[0] (why): "pkg:npm/wigdet" names no pin's package`},
		},
		"a pin with its own Transformer": {
			`matchDepNames: [pkg:github/example/tool], allowedVersions: "*"`,
			[]string{File, "a Transformer of their own", `"pkg:github/example/tool"`},
		},
		"a pin written from a file": {
			`matchDepNames: [pkg:npm/other, "` + written + `"], allowedVersions: "*"`,
			[]string{File, "written from a file", written},
		},
		"two pins of one source": {
			`matchDepNames: [pkg:npm/widget], matchFileNames: [b/env.yaml], allowedVersions: "*"`,
			[]string{widget, "in a/env.yaml, no rule", `in b/env.yaml, {"allowedVersions":"*"}`},
		},
		"pre-releases of no range": {
			"matchDepNames: [pkg:npm/other], ignoreUnstable: false",
			[]string{File, `ignoreUnstable: false needs allowedVersions: "*"`},
		},
		"an age with no cutoff": {
			"matchDepNames: [pkg:npm/other], minimumReleaseAge: 0 days", []string{"no such day"},
		},
	} {
		got, err := rulesOf(t, c.rule)
		if err == nil || got != "" {
			t.Errorf("%s: %s, %v; want an error alone", name, got, err)

			continue
		}

		for _, want := range c.want {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%s: %v; want it to say %q", name, err, want)
			}
		}
	}
}

// Without a stated range a pin takes patches of its version, and is held where it is at
// no one version with a major, a minor and a patch, or at an APK's.
func TestPatchesOnly(t *testing.T) {
	const npm = "pkg:npm/a"

	patches := rule{AllowedVersions: "~1.2.3"}

	for name, c := range map[string]struct {
		purl     string
		versions []string
		want     rule
	}{
		"a version":          {npm, []string{"1.2.3"}, patches},
		"a tag, twice":       {npm, []string{"v1.2.3", "v1.2.3"}, patches},
		"a pre-release":      {npm, []string{"v1.2.0-rc.1"}, rule{AllowedVersions: "~1.2.0-rc.1"}},
		"build metadata":     {npm, []string{"1.2.3+b7"}, patches},
		"no patch":           {npm, []string{"v1.2"}, rule{Held: true}},
		"a commit":           {npm, []string{strings.Repeat("1a", 20)}, rule{Held: true}},
		latest:               {npm, []string{latest}, rule{Held: true}},
		"versions that vary": {npm, []string{"1.2.3", "1.2.4"}, rule{Held: true}},
		"an APK":             {"pkg:apk/wolfi/a", []string{"1.2.3-r0"}, rule{Held: true}},
	} {
		pins := make([]*marked.Pin, len(c.versions))
		for i, at := range c.versions {
			pins[i] = &marked.Pin{}
			pins[i].Purl, pins[i].Version = c.purl, at
		}

		if got := patchesOnly(rule{}, pins); got != c.want {
			t.Errorf("%s: %+v; want %+v", name, got, c.want)
		}
	}
}

// The policy is read from its file, and a workspace without one states nothing. The
// workspace's own Transformers are the ones it leaves out.
func TestRead(t *testing.T) {
	now := func(int) (string, error) { return "now", nil }

	patches := `{"` + next + `":{"allowedVersions":"~1.0.0"},"` + other +
		`":{"allowedVersions":"~1.0.0"},"` + widget + `":{"allowedVersions":"~1.0.0"}}`
	if got, err := Read(t.Context(), files, passes, now); err != nil || got != patches {
		t.Errorf("without a policy: %s, %v; want %s", got, err, patches)
	}

	if got, err := Read(t.Context(), tree.Files{}, passes, now); err != nil || got != "" {
		t.Errorf("without a pin: %s, %v", got, err)
	}

	stated := tree.Files{
		toolFile: "apiVersion: github.com/v1alpha1\nkind: Transformer\n" +
			"metadata:\n  name: " + next + "\n",
		File: "packageRules:\n- description: why\n  matchDepNames: [\"pkg:*/**\"]\n" +
			"  minimumReleaseAge: 1 days\n",
	}
	maps.Copy(stated, files)

	const waits = `{"allowedVersions":"~1.0.0","releasedBefore":"now"}`

	want := `{"` + other + `":` + waits + `,"` + widget + `":` + waits + `}`
	if got, err := Read(t.Context(), stated, passes, now); err != nil || got != want {
		t.Errorf("Read = %s, %v; want %s", got, err, want)
	}

	stated[File] = notARule
	if got, err := Read(t.Context(), stated, passes, now); err == nil ||
		!strings.HasPrefix(err.Error(), File+": ") {
		t.Errorf("Read of an option that is not a rule's = %s, %v", got, err)
	}
}

// A pin with a marker alone follows the policy by its own file, and is looked up once
// with the others of its source.
func TestReadMarkedAlone(t *testing.T) {
	const line = "package a\n\nconst a = \"1.0.0\" // pin: pkg:npm/"

	const rules = "packageRules:\n- {description: why, matchFileNames: [a/pinned.go], " +
		"allowedVersions: \"*\"}\n"

	source := tree.Files{File: rules, "a/pinned.go": line + "other\n"}
	cutoff := func(int) (string, error) { return "", nil }

	want := `{"` + other + `":{"allowedVersions":"*"}}`
	if got, err := Read(t.Context(), source, passes, cutoff); err != nil || got != want {
		t.Errorf("Read = %s, %v; want %s", got, err, want)
	}

	source["b/env.yaml"] = pin("B", "pkg:npm/other", other)

	if got, err := Read(t.Context(), source, passes, cutoff); err == nil ||
		!strings.Contains(err.Error(), "a/pinned.go") || !strings.Contains(err.Error(), "b/env.yaml") {
		t.Errorf("Read = %s, %v; want an error that names both files", got, err)
	}

	// A rule for a pin nothing can look up moves nothing.
	source = tree.Files{
		File: rules, "a/pinned.go": strings.Replace(line, "npm/", "golang/go", 1) + "\n",
	}
	if got, err := Read(t.Context(), source, passes, cutoff); err == nil {
		t.Errorf("Read = %s; want an error", got)
	}
}

// Each pin's cutoff is that of the days its rule states, or of the workspace's. A pin
// whose Transformer is explicit has the workspace's, though a rule covers it too.
func TestCutoffs(t *testing.T) {
	day := func(days int) (time.Time, error) {
		if days < 0 {
			return time.Time{}, errors.New("no such day")
		}

		return time.Unix(int64(days), 0), nil
	}
	stated := tree.Files{
		toolFile: "apiVersion: github.com/v1alpha1\nkind: Transformer\n" +
			"metadata:\n  name: " + next + "\n",
		File: "packageRules:\n- description: why\n  matchDepNames: [pkg:npm/widget, " +
			"\"pkg:github/**\"]\n" +
			"  minimumReleaseAge: 7 days\n",
	}
	maps.Copy(stated, files)

	cutoffOf, err := Cutoffs(t.Context(), stated, passes, 3, day)
	if err != nil {
		t.Fatal(err)
	}

	for pin, want := range map[marker.Pin]int64{
		{File: aFile, Line: 1}: 7, {File: aFile, Line: 2}: 3,
		{File: bFile, Line: 1}: 7, {File: bFile, Line: 2}: 3,
	} {
		if got := cutoffOf(&pin).Unix(); got != want {
			t.Errorf("%s:%d has the cutoff of %d days; want %d", pin.File, pin.Line, got, want)
		}
	}

	if _, err := Cutoffs(t.Context(), stated, passes, -1, day); err == nil {
		t.Error("Cutoffs of a negative age: want an error")
	}
}
