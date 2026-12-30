// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package behind_test

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/requirements"

	"dagger/pins/behind"
)

const (
	first, second = "a/go.mod", "b/go.mod"
	cluster       = "clusters/first.yaml"

	// running is the server's version, and the others name a requirement in what allowed says.
	running  = "1.38.2"
	ofFirst  = first + " example.com/client"
	ofSecond = second + " example.com/client"

	begin = "# BEGIN " + behind.Region + "\n"
	end   = "# END " + behind.Region + "\n"

	client = "pkg:golang/example.com/client"
	server = "pkg:github/example/server"
	// apart is numbered apart from its server, and keeps any patch.
	apart = "pkg:golang/example.com/**@0.{{minor}} !pkg:golang/example.com/other " + server

	anywhere = "- description: Anywhere.\n  matchDepNames:\n  - pkg:golang/**\n" +
		"  allowedVersions: \"*\"\n"
)

// workspace returns a workspace whose server is at version, and whose policy has rules
// before the region.
func workspace(version, rules string) tree.Files {
	return tree.Files{
		first: "module example.com/a\n\nrequire (\n\texample.com/client v0.37.1\n" +
			"\texample.com/other v1.9.0\n\texample.com/api v0.36.0 // indirect\n" +
			"\texample.com/local v0.99.0\n)\n\nreplace example.com/local => ../local\n",
		second:      "module example.com/b\n\nrequire example.com/client v0.38.4\n",
		cluster:     "server: " + version + " # pin: " + server + "\n",
		policy.File: "packageRules:\n" + rules + begin + end,
	}
}

// apply returns source with the rules of statements written.
func apply(t *testing.T, source tree.Files, statements ...string) tree.Files {
	t.Helper()

	edits, err := behind.Rules(t.Context(), source, statements)
	if err != nil {
		t.Fatal(err)
	}

	got := maps.Clone(source)
	for i := range edits {
		got[edits[i].Path] = edits[i].Contents
	}

	return got
}

// allowed returns the range that the policy of source gives each requirement, by its go.mod
// and module, and leaves out one that has none.
func allowed(t *testing.T, source tree.Files) map[string]string {
	t.Helper()

	rules, err := policy.Stated(t.Context(), source)
	if err != nil {
		t.Fatalf("%v:\n%s", err, source[policy.File])
	}

	all, err := requirements.All(t.Context(), source)
	if err != nil {
		t.Fatal(err)
	}

	ranges := map[string]string{}

	for i := range all {
		if u := rules.For(&all[i].Pin); u.AllowedVersions != "" {
			ranges[all[i].File+" "+all[i].Module] = u.AllowedVersions
		}
	}

	return ranges
}

func TestRules(t *testing.T) {
	for name, c := range map[string]struct {
		version, rules, statement string
		want                      map[string]string
	}{
		"any patch, in patches alone": {running, "", apart, map[string]string{
			ofFirst: "~0.37 <0.39.0", "a/go.mod example.com/api": "~0.36 <0.39.0",
			ofSecond: "~0.38 <0.39.0",
		}},
		"the server's patch": {
			"v1.38.2+build", anywhere, client + "@0.{{minor}}.{{patch}} " + server + " clusters/*",
			map[string]string{
				ofFirst: "<=0.38.2", ofSecond: "<=0.38.2",
				"a/go.mod example.com/api": "*", "a/go.mod example.com/other": "*",
				"a/go.mod example.com/local": "*",
			},
		},
		"a pre-release, and the major version": {
			"0.38.0-beta.1", "", client + "@{{major}}.{{minor}}.{{patch}} " + server,
			map[string]string{
				ofFirst:  "~0.37 <=0.38.0-beta.1",
				ofSecond: "~0.38 <=0.38.0-beta.1",
			},
		},
		"two clients": {
			running, "", client + "@0.{{minor}} pkg:golang/example.com/api@0.37 " + server, nil,
		},
	} {
		t.Run(name, func(t *testing.T) {
			if c.want == nil {
				_, err := behind.Rules(t.Context(), workspace(c.version, c.rules), []string{c.statement})
				if err == nil || !strings.Contains(err.Error(), `has the version "0.37"`) {
					t.Errorf("Rules = %v, want a version that isn't the server's refused", err)
				}

				return
			}

			got := apply(t, workspace(c.version, c.rules), c.statement)
			if is := allowed(t, got); !maps.Equal(is, c.want) {
				t.Errorf("the policy allows %q, want %q:\n%s", is, c.want, got[policy.File])
			}

			if again := apply(t, got, c.statement); again[policy.File] != got[policy.File] {
				t.Errorf("written again, the rules differ:\n%s", again[policy.File])
			}

			if none := apply(t, got); none[policy.File] != workspace("", c.rules)[policy.File] {
				t.Errorf("without a statement the rules stay:\n%s", none[policy.File])
			}
		})
	}

	got := apply(t, workspace(running, ""), apart)
	want := "- description: A client of " + server + ", which " + cluster +
		" has at 1.38.2, stays at or behind it.\n  matchFileNames:\n  - \"a/go.mod\"\n"

	if !strings.Contains(got[policy.File], want) {
		t.Errorf("the policy doesn't say %q:\n%s", want, got[policy.File])
	}
}

// A server that moves takes the ranges with it.
func TestServerMoves(t *testing.T) {
	source := apply(t, workspace(running, anywhere), apart)
	source[cluster] = strings.Replace(source[cluster], running, "1.39.0", 1)

	moved := allowed(t, apply(t, source, apart))
	if got := moved[ofSecond]; got != "<0.40.0" {
		t.Errorf("a client of the server that moved may move to %q, want <0.40.0", got)
	}
}

func TestRefused(t *testing.T) {
	const template, noRelease = client + "@0.{{minor}} ", "want a minor release"

	twice := workspace(running, "")
	twice["clusters/second.yaml"] = "server: 1.37.0 # pin: " + server + "\n"

	for name, c := range map[string]struct {
		source    tree.Files
		statement string
		want      string
	}{
		"no client": {nil, server, "names no client"},
		"no server": {nil, template, "names no server"},
		"two servers": {
			nil, template + server + " " + server + "2", `server2" is a second server`,
		},
		"no such client": {
			nil, "pkg:golang/example.com/cleint@0.{{minor}} " + server,
			"requires the client pkg:golang/example.com/cleint",
		},
		"no such server": {nil, template + server + "s", "is of the server " + server + "s"},
		"no such file":   {nil, template + server + " cluster/*", `"cluster/*" is no purl`},
		"a server elsewhere": {
			twice, template + server + " a/go.mod clusters/*", `"a/go.mod" is no purl`,
		},
		"two versions": {
			twice, template + server,
			"at 1.38.2 in clusters/first.yaml:1 and at 1.37.0 in clusters/second.yaml:1",
		},
		"a misspelled name":   {nil, client + "@0.{{minr}} " + server, "has {{minr}}, which is none"},
		"no release":          {nil, client + "@{{minor}} " + server, noRelease},
		"a patch of its own":  {nil, client + "@0.{{minor}}.1 " + server, noRelease},
		"a patch for a minor": {nil, client + "@0.{{patch}} " + server, noRelease},
		"a patch first":       {nil, client + "@{{patch}}.{{minor}} " + server, noRelease},
		"no Go module":        {nil, "pkg:npm/client@0.{{minor}} " + server, "only a Go module"},
		"what is left out":    {nil, template + server + " !pkg:npm/client", "is no Go module"},
		"no version": {
			workspace("latest", ""), template + server, `its version "latest" is not a whole one`,
		},
		"no region": {
			tree.Files{first: twice[first], cluster: twice[cluster]}, template + server, "has no region",
		},
	} {
		t.Run(name, func(t *testing.T) {
			if c.source == nil {
				c.source = workspace(running, "")
			}

			_, err := behind.Rules(t.Context(), c.source, []string{c.statement})
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("Rules = %v, want an error with %q", err, c.want)
			}

			if name == "no region" {
				return
			}

			if _, err = behind.Check(t.Context(), c.source, []string{c.statement}); err == nil {
				t.Error("Check judges what Rules refuses")
			}
		})
	}

	if _, err := behind.Rules(t.Context(), twice, []string{
		template + server + " clusters/first.yaml",
	}); err != nil {
		t.Errorf("Rules with the file of one server: %v", err)
	}

	if _, err := behind.Rules(t.Context(), workspace(running, ""), []string{
		template + server, client + "@0.{{minor}}.{{patch}} " + server,
	}); err == nil || !strings.Contains(err.Error(), "let one statement") {
		t.Errorf("Rules of one client in two statements = %v, want it refused", err)
	}
}

func TestCheck(t *testing.T) {
	const patches = client + "@0.{{minor}}.{{patch}} " + server

	for name, c := range map[string]struct {
		version, rules, statement string
		// want are the file, the line and a part of the message of each.
		want []string
	}{
		"behind":                {running, "", apart, nil},
		"at the server's patch": {"1.38.4", "", patches, nil},
		"ahead of the server's patch": {
			"1.38.3", "", patches, []string{
				"b/go.mod:3 example.com/client v0.38.4 is ahead of its server " + server +
					", which clusters/first.yaml:1 has at 1.38.3: the newest it may be is v0.38.3. Lower it,",
			},
		},
		"a minor ahead, and one that is indirect": {
			"1.35.0", "", apart, []string{
				"a/go.mod:4 the newest it may be is v0.35, any patch. Lower it, or",
				"a/go.mod:6 brings it in: `go mod why -m example.com/api` says which",
				"b/go.mod:3 Lower it",
			},
		},
		"a major ahead": {
			"1.99.0", "", "pkg:golang/example.com/other@0.{{minor}} " + server, []string{
				"a/go.mod:5 example.com/other v1.9.0 is ahead",
			},
		},
		"what is left out for nothing": {
			running, "", apart + " !pkg:golang/example.com/older", []string{
				"update-policy.yaml:0 leaves out pkg:golang/example.com/older",
			},
		},
		"no version in common": {
			running, strings.Replace(anywhere, `"*"`, `">=0.39.0"`, 1), client + "@0.{{minor}} " + server,
			[]string{
				"update-policy.yaml:0 no version of example.com/client in a/go.mod",
				"update-policy.yaml:0 no version of example.com/client in b/go.mod",
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			checked, err := behind.Check(t.Context(),
				apply(t, workspace(c.version, c.rules), c.statement), []string{c.statement})
			if err != nil {
				t.Fatal(err)
			}

			if !slices.Contains(checked.Files, first) {
				t.Errorf("Check examined %q, want %s among them", checked.Files, first)
			}

			wrong := checked.Wrong
			if len(wrong) != len(c.want) {
				t.Fatalf("Check = %+v, want %d", wrong, len(c.want))
			}

			for i, want := range c.want {
				place, says, _ := strings.Cut(want, " ")

				if fmt.Sprintf("%s:%d", wrong[i].File, wrong[i].Line) != place ||
					!strings.Contains(wrong[i].Message, says) {
					t.Errorf("Check[%d] = %+v, want %s that says %q", i, wrong[i], place, says)
				}
			}
		})
	}

	if checked, err := behind.Check(t.Context(), tree.Files{}, nil); err != nil ||
		len(checked.Wrong)+len(checked.Files)+len(checked.Unjudged) > 0 {
		t.Errorf("Check without a statement = %+v, %v, want nothing", checked, err)
	}
}

// A client that a go.mod replaces by another version of itself is judged by that version, and
// one it reads from elsewhere is named as not judged. Neither has a rule, since nothing moves it.
func TestReplaced(t *testing.T) {
	const (
		statement = client + "@0.{{minor}} " + server
		requires  = "module example.com/a\n\nrequire example.com/client v0.38.1\n\n"
		ahead     = "a/go.mod:5 example.com/client v0.39.0 is ahead of its server " + server +
			", which clusters/first.yaml:1 has at 1.38.2: the newest it may be is v0.38, any patch. " +
			"A replace directive says so: lower its version, or move the server first"
	)

	for name, c := range map[string]struct {
		replace, wrong, unjudged string
		// ruled is whether the requirement has a rule.
		ruled bool
	}{
		"a version ahead": {
			replace: "replace example.com/client => example.com/client v0.39.0\n", wrong: ahead,
		},
		"a version behind": {replace: "replace example.com/client => example.com/client v0.38.9\n"},
		"the version required": {
			replace: "replace example.com/client v0.38.1 => example.com/client v0.39.0\n", wrong: ahead,
		},
		"another version than the one required": {
			replace: "replace example.com/client v0.38.0 => example.com/client v0.39.0\n", ruled: true,
		},
		"a directory": {
			replace:  "replace example.com/client => ../client\n",
			unjudged: "example.com/client, which a/go.mod:5 replaces by ../client",
		},
		"another module": {
			replace:  "replace example.com/client => example.com/fork v0.30.0\n",
			unjudged: "example.com/client, which a/go.mod:5 replaces by example.com/fork",
		},
	} {
		t.Run(name, func(t *testing.T) {
			source := workspace(running, "")
			source[first] = requires + c.replace
			delete(source, second)
			source = apply(t, source, statement)

			if _, ruled := allowed(t, source)[ofFirst]; ruled != c.ruled {
				t.Errorf("it has a rule: %t, want %t:\n%s", ruled, c.ruled, source[policy.File])
			}

			checked, err := behind.Check(t.Context(), source, []string{statement})
			if err != nil {
				t.Fatal(err)
			}

			wrong := make([]string, len(checked.Wrong))
			for i, w := range checked.Wrong {
				wrong[i] = fmt.Sprintf("%s:%d %s", w.File, w.Line, w.Message)
			}

			if got := strings.Join(wrong, "; "); got != c.wrong {
				t.Errorf("Check found %q, want %q", got, c.wrong)
			}

			if got := strings.Join(checked.Unjudged, "; "); got != c.unjudged {
				t.Errorf("Check could not judge %q, want %q", got, c.unjudged)
			}

			if judged := slices.Contains(checked.Files, first); judged != (c.unjudged == "") {
				t.Errorf("Check examined %q", checked.Files)
			}
		})
	}
}
