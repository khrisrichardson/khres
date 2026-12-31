// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
	pinsrenovate "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/renovate"
	pinsreport "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/report"

	"dagger/pins/lookups"
	"dagger/pins/updates"
)

// A pin that a rule leaves to something else is in no question, neither to a registry nor
// to the repository it is a commit of. The lookup is clean without it, names it with the
// rule, and still could not run when the registry of another refuses.
func TestLookup_Skipped(t *testing.T) {
	const rules = "env: {GOPRIVATE: git.example/team}\npackageRules:\n" +
		"- description: a script moves them\n  enabled: false\n" +
		"  matchDepNames: ['pkg:github/hidden/**', 'pkg:oci/hidden?repository_url=git.example/**']\n"

	stated, err := policy.Read(rules)
	if err != nil {
		t.Fatal(err)
	}

	source := tree.Files{"env.yaml": "A: 1.0.0 # pin: pkg:npm/widget\n" +
		"B: 1.0.0 # pin: pkg:oci/hidden?repository_url=git.example/hidden\n" +
		"C: hidden/tool@" + strings.Repeat("a", 40) + " # pin: pkg:github/hidden/tool\n" +
		"D: v1.0.0 # pin: pkg:golang/git.example/team/lib\n"}

	pins, err := renovatePins(t.Context(), source, stated,
		func(_ context.Context, url string) (map[string]string, error) {
			t.Errorf("read the tags of %s, which a rule leaves to something else", url)

			return nil, errors.ErrUnsupported
		})
	if err != nil {
		t.Fatal(err)
	}

	asked, err := pinsrenovate.Ask(pins, stated)
	if err != nil {
		t.Fatal(err)
	}

	if len(asked.Runs) != 1 ||
		strings.Contains(asked.Runs[0].Config+asked.Runs[0].Packages, "hidden") {
		t.Errorf("asked %+v; want the registry of the public pin alone, about it alone", asked.Runs)
	}

	for want, answer := range map[outcome.Outcome]pinsrenovate.Answer{
		outcome.Clean: {
			Log: `{"msg":"Repository finished"}`,
			Report: `{"repositories":{"local":{"packageFiles":{"jsonata":[{"deps":` +
				asked.Runs[0].Packages + `}]}}}}`,
		},
		outcome.CouldNotRun: {Err: errors.New("status 429")},
	} {
		found, problems := asked.Found(map[string]pinsrenovate.Answer{asked.Runs[0].Registry: answer})
		of := &lookups.LookedUp{Found: found, Problems: problems}
		run := outcome.NewRun("pins lookup", "v0.0.0")
		lookedUp(run, of)

		if got := outcome.Of(run); got != want || len(of.Unread()) > 1 {
			t.Errorf("outcome = %s for %q; want %s, and the public pin alone", got, of.Unread(), want)
		}

		skipped := of.Skipped()
		if len(skipped) != 3 || !strings.HasSuffix(skipped[0], "false: a script moves them") ||
			!strings.HasSuffix(skipped[2], updates.IsPrivate) {
			t.Errorf("Skipped = %q; want the three others, each with its reason", skipped)
		}
	}
}

// A lookup in which registries refuse could not run, and names each of their pins. Its
// report has what the others answered.
func TestAnswersTo(t *testing.T) {
	const refused = `{"msg":"Host error","err":{"message":"status 429"}}
{"msg":"Repository finished","result":"external-host-error","exitCode":7}`

	source := tree.Files{"env.yaml": "A: 1.0.0 # pin: pkg:npm/widget\n" +
		"B: 1.0.0 # pin: pkg:oci/b?repository_url=one.example/b\n" +
		"C: 1.0.0 # pin: pkg:oci/c?repository_url=two.example/c\n"}

	pins, err := renovatePins(t.Context(), source, &policy.Policy{}, nil)
	if err != nil {
		t.Fatal(err)
	}

	asked, err := pinsrenovate.Ask(pins, &policy.Policy{MinimumReleaseAge: "0 days"})
	if err != nil {
		t.Fatal(err)
	}

	for name, refusing := range map[string][]string{
		"none": nil, "one": {"one.example"}, "two at once": {"one.example", "two.example"},
	} {
		t.Run(name, func(t *testing.T) {
			// Renovate repeats what it was asked of a pin with nothing newer.
			found, problems := asked.Found(answersTo(asked.Runs,
				func(run *pinsrenovate.Run) pinsrenovate.Answer {
					if slices.Contains(refusing, run.Registry) {
						return pinsrenovate.Answer{Log: refused}
					}

					return pinsrenovate.Answer{
						Log: `{"msg":"Repository finished"}`,
						Report: `{"repositories":{"local":{"packageFiles":{"jsonata":[{"deps":` +
							run.Packages + `}]}}}}`,
					}
				}))

			run := outcome.NewRun("pins lookup", "v0.0.0")
			lookedUp(run, &lookups.LookedUp{Found: found, Problems: problems})

			want, says := outcome.Clean, ""
			if err := outcome.Err(run); err != nil {
				says = err.Error()
			}

			if len(refusing) > 0 {
				want = outcome.CouldNotRun
			}

			if got := outcome.Of(run); got != want || strings.Count(says, "429") != len(refusing) {
				t.Errorf("outcome = %s for %q, want %s for the pins of %q", got, says, want, refusing)
			}

			if found[0].State != pinsreport.Current {
				t.Errorf("found %+v, want the pin that was answered current", found[0])
			}
		})
	}
}

// A commit pinned alone is given its tag, from tags read once for each repository. A
// repository whose tags cannot be read costs its own pins, which say why, and one of
// another registry has none read.
func TestRenovatePins(t *testing.T) {
	commit, engine := strings.Repeat("a", 40), strings.Repeat("0", 64)
	action := func(name string) string {
		return "- uses: example/" + name + "@" + commit + " # pin: pkg:github/example/" + name + "\n"
	}

	const own = "pkg:github/example/own?repository_url=https://git.example"

	source := tree.Files{
		"a/action.yaml": action("tool") + action("tool") + action("gone") + action("gone") +
			"- uses: example/own@" + commit + " # pin: " + own + "\n",
		"b/env.yaml": "A: 1.0.0 # pin: pkg:npm/widget\n" +
			"B: registry.example/engine:v1@sha256:" + engine +
			" # pin: pkg:oci/engine?repository_url=registry.example/engine" +
			" # kpt-set: registry.example/engine:${dagger.toml}@${dagger.toml@digest}\n",
	}
	unreadable := errors.New("no such repository")

	var asked []string

	pins, err := renovatePins(t.Context(), source, &policy.Policy{},
		func(_ context.Context, url string) (map[string]string, error) {
			asked = append(asked, url)
			if strings.HasSuffix(url, "/gone") {
				return nil, unreadable
			}

			return map[string]string{"v1.2.3": commit}, nil
		})
	if err != nil {
		t.Fatal(err)
	}

	slices.Sort(asked)

	if !slices.Equal(asked, []string{
		"https://github.com/example/gone", "https://github.com/example/tool",
	}) {
		t.Errorf("read the tags of %q; want each repository once", asked)
	}

	type known struct{ tag, follows, why string }

	want := map[string]known{
		githubTool:                {tag: "v1.2.3"},
		"pkg:github/example/gone": {why: unreadable.Error()},
		"pkg:npm/widget":          {},
		own:                       {},
		"pkg:oci/engine?repository_url=registry.example/engine": {follows: "dagger.toml"},
	}

	for i := range pins {
		got := known{tag: pins[i].Tag, follows: pins[i].Follows}
		if pins[i].Untold != nil {
			got.why = pins[i].Untold.Error()
		}

		if got != want[pins[i].Written] {
			t.Errorf("%s: %+v; want %+v", pins[i].Written, got, want[pins[i].Written])
		}
	}

	if len(pins) != 7 {
		t.Errorf("%d pins, want 7", len(pins))
	}
}
