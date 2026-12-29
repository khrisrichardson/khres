// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package moves

import (
	"errors"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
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
	foundUnsigned                 = "unsigned"
)

// foundGone is what a publisher says of a package it withdrew.
const foundGone = "every version is deprecated: use b"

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
	t *testing.T, before, after string, held []heldPin, unchecked error, results ...Result,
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
		result      *Result
		want        pinsreport.State
		to, why     string
		publishedAt string
		withdrawn   string
	}{
		"nothing reported":  {why: "no pin transformer"},
		"no reason":         {result: &Result{}, why: "no one knows"},
		"an unknown reason": {result: &Result{Reason: "later"}, why: "later"},
		"unreadable": {
			result: &Result{Reason: transform.ReasonUnreadable, Detail: foundDown}, why: foundDown,
		},
		"current": {
			result: &Result{Reason: transform.ReasonCurrent}, want: pinsreport.Current,
		},
		"current at a young": {
			result: &Result{Reason: transform.ReasonCurrent, Young: foundWas},
			want:   pinsreport.Current,
		},
		"a newer is young": {
			result: &Result{
				Reason: transform.ReasonCurrent, Young: foundYoung, Published: foundWhen,
			},
			want: pinsreport.Held, to: foundYoung, publishedAt: foundWhen,
		},
		"every version is young": {
			result: &Result{
				Reason: transform.ReasonHeldFloor, Young: foundYoung, Published: foundWhen,
			},
			want: pinsreport.Held, to: foundYoung, publishedAt: foundWhen,
		},
		"no version has a known date": {
			result: &Result{Reason: transform.ReasonHeldUndated, Young: foundYoung},
			want:   pinsreport.Held, to: foundYoung,
		},
		"its policy holds it": {
			result: &Result{Reason: transform.ReasonHeldPolicy, Young: foundTo, Detail: "policy"},
			want:   pinsreport.Held, to: foundTo, why: "policy",
		},
		"its policy holds it at the newest": {
			result: &Result{Reason: transform.ReasonHeldPolicy, Young: foundWas},
			want:   pinsreport.Current,
		},
		"every version is withdrawn": {
			result: &Result{Reason: transform.ReasonHeldAllWithdrawn, Detail: foundGone},
			want:   pinsreport.Current, withdrawn: foundGone,
		},
		"another file moved": {
			result: &Result{Reason: transform.ReasonNewest, File: foundOther, Version: foundTo},
			want:   pinsreport.Current,
		},
		"another file moved, in a run that failed": {
			result: &Result{
				Reason: transform.ReasonNewest, File: foundOther, Failed: true, Version: foundTo,
			},
			want: pinsreport.Current,
		},
		"another line moved, in a run that failed": {
			result: &Result{
				Reason: transform.ReasonNewest, File: foundFile, Failed: true, Version: foundWas,
			},
			want: pinsreport.Current,
		},
	} {
		t.Run(name, func(t *testing.T) {
			var results []Result

			if c.result != nil {
				c.result.Setter = foundNpm
				results = append(results, *c.result)
			}

			got := findOne(t, npmPin, npmPin, nil, nil, results...)
			if got.State != c.want || got.To.Version != c.to || got.Published != c.publishedAt ||
				got.Withdrawn != c.withdrawn || !strings.Contains(got.Why, c.why) {
				t.Errorf("found %+v; want state %d to %q, saying %q", got, c.want, c.to, c.why)
			}
		})
	}

	for _, reason := range []string{
		transform.ReasonNewest, transform.ReasonFloor, transform.ReasonVulnerability,
		transform.ReasonFollows,
	} {
		got := findOne(t, npmPin, npmPin, nil, nil, Result{
			Setter: foundNpm, File: foundFile, Reason: reason, Version: foundTo, Failed: true,
		})
		if got.State != pinsreport.Held || got.To.Version != foundTo ||
			got.Fixes != (reason == transform.ReasonVulnerability) {
			t.Errorf("%s in a failed run: found %+v; want it held at %s", reason, got, foundTo)
		}
	}
}

// A branch keeps its name when it moves, so a run that failed, which moves nothing, can't
// say that a pin of one is current.
func TestFoundBranchInAFailedRun(t *testing.T) {
	branch := "X: main@sha1:" + strings.Repeat("a", 40) + " # pin: pkg:github/siderolabs/talos\n"
	result := Result{
		Setter: foundTalos, File: foundFile, Reason: transform.ReasonNewest, Version: "main",
	}

	if got := findOne(t, branch, branch, nil, nil, result); got.State != pinsreport.Current {
		t.Errorf("a run that did not fail: found %+v; want it current", got)
	}

	result.Failed = true

	got := findOne(t, branch, branch, nil, nil, result)
	if got.State != pinsreport.Unreadable || !strings.Contains(got.Why, "whether main is at") {
		t.Errorf("a failed run: found %+v; want it unreadable, saying why", got)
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
	result := Result{
		Setter: foundImage, File: foundFile, Reason: transform.ReasonVulnerability, Detail: "GO-1",
		Version: "v1.1.0", Young: "v1.2.0",
	}

	got := findOne(t, before, after, nil, nil, result)
	if got.State != pinsreport.Moves || got.To.Value() != "v1.1.0@sha256:"+strings.Repeat("b", 64) ||
		got.Pin.Version != "v1.0.0" || got.Newer != "v1.2.0" || !got.Fixes || got.Why != "GO-1" {
		t.Errorf("found %+v; want the move", got)
	}

	unsigned := []heldPin{{Setter: foundImage, Reason: foundUnsigned}}

	got = findOne(t, before, after, unsigned, nil, result)
	if got.State != pinsreport.Held || got.To.Version != "v1.1.0" ||
		!strings.Contains(got.Why, foundUnsigned) {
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
		[]Result{{Setter: foundTalos, Reason: transform.ReasonCurrent}}, nil, nil)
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
	current := Result{Reason: transform.ReasonCurrent, Setter: foundNpm}

	if got := findOne(t, alone, alone, nil, nil, current); got.State != pinsreport.Current {
		t.Errorf("found %+v; want it current", got)
	}

	if got := findOne(t, alone, alone, nil, nil); got.State != pinsreport.Unreadable {
		t.Errorf("found %+v; want it unreadable", got)
	}

	after := strings.Replace(alone, foundWas, foundTo, 1)
	newest := Result{Reason: transform.ReasonNewest, Setter: foundNpm, Version: foundTo}

	if got := findOne(t, alone, after, nil, nil, newest); got.State != pinsreport.Moves ||
		got.To.Version != foundTo {
		t.Errorf("found %+v; want it to move to %s", got, foundTo)
	}

	held := []heldPin{{Setter: foundNpm, Reason: foundUnsigned}}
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

// Why a transformer failed says what each source it could not read said, once, and
// nothing of one it could.
func TestFailed(t *testing.T) {
	down := foundNpm + ": " + foundDown
	results := []Result{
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
