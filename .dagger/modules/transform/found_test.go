// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	pinsreport "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/report"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/transform"

	"dagger/transform/marked"
)

const (
	foundFile  = "a/env.yaml"
	foundOther = "b/env.yaml"
	foundNpm   = "https://www.npmjs.com/package/prettier"
	foundTalos = "https://github.com/siderolabs/talos.git"
	foundNext  = foundTalos + "?next"
	foundImage = "ghcr.io/siderolabs/omni"

	foundWas, foundTo, foundYoung = "3.10.3", "3.11.0", "3.12.0"
	foundWhen                     = "2026-12-22T01:02:03Z"
	foundDown                     = "connection refused"
)

// npmPin is a file with the pin of prettier at foundWas.
const npmPin = "PRETTIER: " + foundWas + " # pin: pkg:npm/prettier # kpt-set: ${" + foundNpm + "}\n"

// pinsOf returns the marked pins of a file with contents.
func pinsOf(t *testing.T, contents string) []marked.Pin {
	t.Helper()

	pins, err := marked.Read(t.Context(), tree.Files{foundFile: contents})
	if err != nil {
		t.Fatal(err)
	}

	return pins
}

// findOne returns what was found of the one pin of before that became after.
func findOne(
	t *testing.T, before, after string, held []heldPin, unchecked error, results ...engineResult,
) pinsreport.Found {
	t.Helper()

	found, err := foundPins(pinsOf(t, before), pinsOf(t, after), results, held, unchecked)
	if err != nil {
		t.Fatal(err)
	}

	if len(found) != 1 || found[0].Pin.File != foundFile {
		t.Fatalf("foundPins = %+v; want the one pin", found)
	}

	return found[0]
}

// Every reason a pin transformer gives has a state, for a pin that stayed and, when
// the transformer failed, for one that would have moved. No result, or a reason no
// one knows, is unreadable, never current.
func TestFoundKept(t *testing.T) {
	for name, c := range map[string]struct {
		result      *engineResult
		want        pinsreport.State
		to, why     string
		publishedAt string
	}{
		"nothing reported":  {why: "no pin transformer"},
		"no reason":         {result: &engineResult{}, why: "no one knows"},
		"an unknown reason": {result: &engineResult{Reason: "later"}, why: "later"},
		"unreadable": {
			result: &engineResult{Reason: transform.ReasonUnreadable, Detail: foundDown}, why: foundDown,
		},
		"current": {
			result: &engineResult{Reason: transform.ReasonCurrent}, want: pinsreport.Current,
		},
		"current at a young": {
			result: &engineResult{Reason: transform.ReasonCurrent, Young: foundWas},
			want:   pinsreport.Current,
		},
		"a newer is young": {
			result: &engineResult{
				Reason: transform.ReasonCurrent, Young: foundYoung, Published: foundWhen,
			},
			want: pinsreport.Held, to: foundYoung, publishedAt: foundWhen,
		},
		"every version is young": {
			result: &engineResult{
				Reason: transform.ReasonHeldFloor, Young: foundYoung, Published: foundWhen,
			},
			want: pinsreport.Held, to: foundYoung, publishedAt: foundWhen,
		},
		"no version has a known date": {
			result: &engineResult{Reason: transform.ReasonHeldUndated, Young: foundYoung},
			want:   pinsreport.Held, to: foundYoung,
		},
		"its policy holds it": {
			result: &engineResult{Reason: transform.ReasonHeldPolicy, Young: foundTo, Detail: "policy"},
			want:   pinsreport.Held, to: foundTo, why: "policy",
		},
		"its policy holds it at the newest": {
			result: &engineResult{Reason: transform.ReasonHeldPolicy, Young: foundWas},
			want:   pinsreport.Current,
		},
		"another file moved": {
			result: &engineResult{Reason: transform.ReasonNewest, File: foundOther, Version: foundTo},
			want:   pinsreport.Current,
		},
		"another file moved, in a run that failed": {
			result: &engineResult{
				Reason: transform.ReasonNewest, File: foundOther, Failed: true, Version: foundTo,
			},
			want: pinsreport.Current,
		},
		"another line moved, in a run that failed": {
			result: &engineResult{
				Reason: transform.ReasonNewest, File: foundFile, Failed: true, Version: foundWas,
			},
			want: pinsreport.Current,
		},
	} {
		t.Run(name, func(t *testing.T) {
			var results []engineResult

			if c.result != nil {
				c.result.Setter = foundNpm
				results = append(results, *c.result)
			}

			got := findOne(t, npmPin, npmPin, nil, nil, results...)
			if got.State != c.want || got.To.Version != c.to || got.Published != c.publishedAt ||
				!strings.Contains(got.Why, c.why) {
				t.Errorf("found %+v; want state %d to %q, saying %q", got, c.want, c.to, c.why)
			}
		})
	}

	for _, reason := range []string{
		transform.ReasonNewest, transform.ReasonFloor, transform.ReasonVulnerability,
		transform.ReasonFollows,
	} {
		got := findOne(t, npmPin, npmPin, nil, nil, engineResult{
			Setter: foundNpm, File: foundFile, Reason: reason, Version: foundTo, Failed: true,
		})
		if got.State != pinsreport.Held || got.To.Version != foundTo ||
			got.Fixes != (reason == transform.ReasonVulnerability) {
			t.Errorf("%s in a failed run: found %+v; want it held at %s", reason, got, foundTo)
		}
	}
}

// A pin that moved says to what, and which newer version was too young; one whose
// new version its signature rule rejects is held, and one whose rule could not be
// asked is unreadable.
func TestFoundMoved(t *testing.T) {
	image := func(version, digit string) string {
		return "OMNI: " + version + "@sha256:" + strings.Repeat(digit, 64) +
			" # pin: pkg:oci/omni?repository_url=" + foundImage + " # kpt-set: ${" + foundImage + "}\n"
	}
	before, after := image("v1.0.0", "a"), image("v1.1.0", "b")
	result := engineResult{
		Setter: foundImage, File: foundFile, Reason: transform.ReasonVulnerability, Detail: "GO-1",
		Version: "v1.1.0", Young: "v1.2.0",
	}

	got := findOne(t, before, after, nil, nil, result)
	if got.State != pinsreport.Moves || got.To.Value() != "v1.1.0@sha256:"+strings.Repeat("b", 64) ||
		got.Pin.Version != "v1.0.0" || got.Newer != "v1.2.0" || !got.Fixes || got.Why != "GO-1" {
		t.Errorf("found %+v; want the move", got)
	}

	got = findOne(t, before, after, []heldPin{{Setter: foundImage, Reason: "unsigned"}}, nil, result)
	if got.State != pinsreport.Held || got.To.Version != "v1.1.0" ||
		!strings.Contains(got.Why, "unsigned") {
		t.Errorf("found %+v; want it held for its signature", got)
	}

	got = findOne(t, before, after, []heldPin{{Setter: foundImage + "-other"}}, nil, result)
	if got.State != pinsreport.Moves {
		t.Errorf("found %+v; want another image's hold to leave it", got)
	}

	got = findOne(t, before, after, nil, errors.New(foundDown), result)
	if got.State != pinsreport.Unreadable || !strings.Contains(got.Why, foundDown) {
		t.Errorf("found %+v; want it unreadable", got)
	}
}

// A second policy on a source is a source of its own: when its result is missing,
// the first one's does not stand in for it. A setter that writes part of a value is
// its source's.
func TestFoundPolicy(t *testing.T) {
	tag := func(name, setter string) string {
		return name + ": v1.14.8@sha1:" + strings.Repeat("a", 40) +
			" # pin: pkg:github/siderolabs/talos # kpt-set: ${" + setter + "}@sha1:${" + setter +
			"?ref/hash/string}\n"
	}
	pins := pinsOf(t, tag("TALOS", foundTalos)+tag("NEXT", foundNext)+
		"uses: siderolabs/talos@"+strings.Repeat("a", 40)+" # pin: pkg:github/siderolabs/talos"+
		" # kpt-set: siderolabs/talos@${"+foundTalos+"?ref/hash/string}\n")

	found, err := foundPins(pins, pins,
		[]engineResult{{Setter: foundTalos, Reason: transform.ReasonCurrent}}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	for i, want := range []pinsreport.State{
		pinsreport.Current, pinsreport.Unreadable, pinsreport.Current,
	} {
		if found[i].State != want {
			t.Errorf("pin %d: found %+v; want state %d", i, found[i], want)
		}
	}
}

// A pin with no setter is one nothing looks up, and one written from a file of the
// workspace follows it.
func TestFoundNotLookedUp(t *testing.T) {
	unknown := "GO: 1.27.5 # pin: pkg:golang/go\n"
	if got := findOne(t, unknown, unknown, nil, nil); got.State != pinsreport.Unreadable ||
		!strings.Contains(got.Why, "no setter names pkg:golang/go") {
		t.Errorf("found %+v; want it unreadable", got)
	}

	follows := "ENGINE: v1.0.0@sha256:" + strings.Repeat("a", 64) + " # pin: pkg:oci/engine" +
		"?repository_url=registry.dagger.io/engine # kpt-set: ${dagger.toml}@${dagger.toml@digest}\n"
	if got := findOne(t, follows, follows, nil, nil); got.State != pinsreport.Follows {
		t.Errorf("found %+v; want it to follow dagger.toml", got)
	}
}

// A pin with a marker alone is found as one with the setter its marker implies is, and
// one that no transformer reports is unreadable.
func TestFoundByMarker(t *testing.T) {
	alone := "PRETTIER: " + foundWas + " # pin: pkg:npm/prettier\n"
	current := engineResult{Reason: transform.ReasonCurrent, Setter: foundNpm}

	if got := findOne(t, alone, alone, nil, nil, current); got.State != pinsreport.Current {
		t.Errorf("found %+v; want it current", got)
	}

	if got := findOne(t, alone, alone, nil, nil); got.State != pinsreport.Unreadable {
		t.Errorf("found %+v; want it unreadable", got)
	}

	after := strings.Replace(alone, foundWas, foundTo, 1)
	newest := engineResult{Reason: transform.ReasonNewest, Setter: foundNpm, Version: foundTo}

	if got := findOne(t, alone, after, nil, nil, newest); got.State != pinsreport.Moves ||
		got.To.Version != foundTo {
		t.Errorf("found %+v; want it to move to %s", got, foundTo)
	}

	held := []heldPin{{Setter: foundNpm, Reason: "unsigned"}}
	if got := findOne(t, alone, after, held, nil, newest); got.State != pinsreport.Held {
		t.Errorf("found %+v; want its signature rule to hold it", got)
	}
}

// Pins that do not line up are not compared.
func TestFoundPinsLost(t *testing.T) {
	one, two := pinsOf(t, npmPin), pinsOf(t, npmPin+npmPin)
	if found, err := foundPins(two, one, nil, nil, nil); err == nil {
		t.Errorf("foundPins = %+v; want a refusal", found)
	}

	moved := pinsOf(t, "# A comment.\n"+npmPin)
	if found, err := foundPins(one, moved, nil, nil, nil); err == nil {
		t.Errorf("foundPins = %+v; want a refusal", found)
	}
}

// Held and current pins are a clean run. One that could not be looked up, or a
// transformer that failed, is not, and its report is still there.
func TestLookedUp(t *testing.T) {
	pin := pinsOf(t, npmPin)[0].Pin

	for name, c := range map[string]struct {
		found    pinsreport.Found
		problems []string
		want     outcome.Outcome
	}{
		"current":    {pinsreport.Found{State: pinsreport.Current}, nil, outcome.Clean},
		"held":       {pinsreport.Found{State: pinsreport.Held}, nil, outcome.Clean},
		"unreadable": {pinsreport.Found{Why: foundDown}, nil, outcome.CouldNotRun},
		"a problem": {
			pinsreport.Found{State: pinsreport.Current}, []string{foundDown}, outcome.CouldNotRun,
		},
	} {
		t.Run(name, func(t *testing.T) {
			c.found.Pin = pin
			run := outcome.NewRun("transform lookup", "v0.0.0")
			lookedUp(run, []pinsreport.Found{c.found}, c.problems)

			if got := outcome.Of(run); got != c.want {
				t.Errorf("outcome = %s; want %s", got, c.want)
			}

			err := outcome.Err(run)
			if (err == nil) != (c.want == outcome.Clean) ||
				err != nil && !strings.Contains(err.Error(), foundDown) {
				t.Errorf("Err = %v", err)
			}
		})
	}
}

// Why a transformer failed says what each source it could not read said, once, and
// nothing of one it could.
func TestFailed(t *testing.T) {
	down := foundNpm + ": " + foundDown
	results := []engineResult{
		{Setter: foundNpm, Reason: reasonUnreadable, Detail: down},
		{Setter: foundImage, Reason: reasonCurrent, Detail: "fine"},
	}

	for failure, want := range map[string]string{
		"npm: 1 errors": "npm: 1 errors\n" + down,
		"npm: " + down:  "npm: " + down,
	} {
		if got := failed(failure, results); got != want {
			t.Errorf("failed(%q) = %q; want %q", failure, got, want)
		}
	}
}
