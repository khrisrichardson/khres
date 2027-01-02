// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/fetch"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/advisories"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
)

const (
	// prettier is the package an npm tool's lock installs at its root that the
	// tests name.
	prettier = "prettier"
	// ghsa1 and ghsa2 are vulnerability IDs the npm tests name.
	ghsa1 = "GHSA-1"
	ghsa2 = "GHSA-2"
)

// lockVerdict on npm findings names the tool by its lock's directory and says
// how its lock takes the fix, and ignores a crate's entry.
func TestLockVerdict_Npm(t *testing.T) {
	f := lockFinding{
		kind: npmKind, owner: prettier, id: ghsa1, dependency: "katex 0.16.47", standing: fixed,
	}
	crate := accepted{Crate: prettier, IDs: []string{ghsa1}, Reason: why}

	err := described(lockVerdict(npmKind, []lockFinding{f}, []accepted{crate},
		"run the overrides generator"))
	for _, want := range []string{
		"npm " + prettier, ghsa1 + " in katex 0.16.47", "overrides generator",
	} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("lockVerdict = %v, want it to mention %q", err, want)
		}
	}

	npm := accepted{Npm: prettier, IDs: []string{ghsa1}, Reason: why}
	if err = described(lockVerdict(npmKind, []lockFinding{f}, []accepted{npm}, "")); err != nil {
		t.Errorf("lockVerdict with the ID accepted = %v, want nil", err)
	}
}

// elsewhere returns lockedWorkspace with its vulnerable package locked from another registry
// than npm's own.
func elsewhere() tree.Files {
	const at = `"version": "` + oldVersion + `"`

	workspace := lockedWorkspace()
	workspace[npmLockFile] = strings.Replace(workspace[npmLockFile],
		at, at+`, "resolved": "https://npm.example.com/mirror/widget.tgz"`, 1)

	return workspace
}

// A package that is locked from another registry is in no request, and takes nothing of the
// public package of its name, but is named as not judged, by the file as without it.
func TestNpmFindings_Elsewhere(t *testing.T) {
	online(t)

	answer := fetch.RetryClient.Transport

	answering(t, func(r *http.Request) (*http.Response, error) {
		sent := ""

		if r.Body != nil {
			body, err := io.ReadAll(r.Body)
			if err != nil {
				return nil, fmt.Errorf("read the request: %w", err)
			}

			sent, r.Body = string(body), io.NopCloser(bytes.NewReader(body))
		}

		if strings.Contains(r.URL.String()+sent, lockedNpm) {
			t.Errorf("asked %s about %s: %s", r.URL, lockedNpm, sent)
		}

		return answer.RoundTrip(r)
	})

	recorded := elsewhere()
	recorded[advisories.Recording] = recordedAdvisories()

	for _, workspace := range []tree.Files{elsewhere(), recorded} {
		// Named once, though two locks have it.
		workspace["b/package-lock.json"] = workspace[npmLockFile]

		judged, err := npmFindings(t.Context(), workspace)
		if err != nil {
			t.Fatal(err)
		}

		if len(judged.found) != 0 || len(judged.unasked) != 0 ||
			!slices.Equal(judged.elsewhere, []string{lockedNpm + " " + oldVersion}) ||
			len(judged.examined) != 2 {
			t.Errorf("npmFindings = %+v, want %s named as not judged alone", judged, lockedNpm)
		}
	}
}

// Once the update policy says that the registry mirrors npm's own, the package is judged as
// any other.
func TestNpmFindings_Mirror(t *testing.T) {
	online(t)

	workspace := elsewhere()
	workspace[policy.File] = "registryAliases: {npm.example.com/mirror: registry.npmjs.org}"

	judged, err := npmFindings(t.Context(), workspace)
	if err != nil || len(judged.found) != 1 || judged.found[0].id != npmID ||
		len(judged.elsewhere) != 0 {
		t.Errorf("npmFindings = %+v, %v; want %s found", judged, err, npmID)
	}
}

// A lock with no package from npm's own registry was not examined, and a workspace with no
// other lock can't be judged. The error names the packages.
func TestNpmFindings_NoneOfNpms(t *testing.T) {
	offline(t)

	workspace := lockedWorkspace()
	workspace["a/.npmrc"] = "registry=https://npm.example.com/"

	judged, err := npmFindings(t.Context(), workspace)
	if err != nil || len(judged.examined) != 0 || judged.whole() {
		t.Fatalf("npmFindings = %+v, %v; want nothing examined, and not all judged", judged, err)
	}

	if err = noneExamined(judged.elsewhere); !strings.Contains(
		err.Error(), "could be judged: 2 locked") ||
		!strings.Contains(err.Error(), "tool 2.0.0, widget 1.0.0") {
		t.Errorf("noneExamined = %v, want an error naming what was not judged", err)
	}

	workspace["b/package-lock.json"] = lockedWorkspace()[npmLockFile]
	workspace[advisories.Recording] = recordedAdvisories()

	judged, err = npmFindings(t.Context(), workspace)
	if err != nil || !slices.Equal(judged.examined, []string{"b/package-lock.json"}) ||
		len(judged.found) != 1 {
		t.Errorf("npmFindings = %+v, %v; want the other lock judged alone", judged, err)
	}
}

// The note counts the packages, names each and says how to name a mirror.
func TestPassedOver(t *testing.T) {
	if got := passedOver(nil); len(got) != 0 {
		t.Errorf("passedOver of none = %v", got)
	}

	got := passedOver([]string{"a 1.0.0", "b 2.0.0"})
	if len(got) != 1 {
		t.Fatalf("passedOver = %v, want one note", got)
	}

	for _, want := range []string{
		"2 locked", "a 1.0.0, b 2.0.0", "registryAliases of update-policy.yaml",
	} {
		if !strings.Contains(got[0].text, want) {
			t.Errorf("passedOver = %q, want it to say %q", got[0].text, want)
		}
	}
}

// npmRoots names each package that a lock installs for its own package or a member of its
// workspaces, whatever kind of dependency it is, and fails on a lock that installs none.
func TestNpmRoots(t *testing.T) {
	const newest = "2.1.0"

	for _, tt := range []struct {
		name, packages string
		want           []lockOwner
	}{
		{
			"dependencies", `"": {"dependencies": {"b": "1", "a": "2"}},
			"node_modules/a": {"version": "2.1.0"}, "node_modules/b": {"version": "1.0.0"}`,
			[]lockOwner{{"a", newest}, {"b", "1.0.0"}},
		},
		{
			"development alone", `"": {"devDependencies": {"a": "2"}},
			"node_modules/a": {"version": "2.1.0", "dev": true}`,
			[]lockOwner{{"a", newest}},
		},
		{
			"optional, and a peer that is not installed", `"": {"optionalDependencies": {"a": "2"},
			"peerDependencies": {"b": "1"}}, "node_modules/a": {"version": "2.1.0"}`,
			[]lockOwner{{"a", newest}},
		},
		{
			"members of workspaces, each with its own version", `"": {"workspaces": ["x", "y"]},
			"x": {"dependencies": {"a": "2"}}, "y": {"devDependencies": {"a": "1"}},
			"node_modules/x": {"resolved": "x", "link": true},
			"node_modules/a": {"version": "2.1.0", "dependencies": {"c": "1"}},
			"node_modules/c": {"version": "1.0.0"},
			"y/node_modules/a": {"version": "1.1.0"}`,
			[]lockOwner{{"a", "1.1.0"}, {"a", newest}},
		},
		{"none", `"": {}, "node_modules/a": {"version": "2.1.0"}`, nil},
	} {
		got, err := npmRoots([]byte(`{"packages": {` + tt.packages + `}}`))
		if !slices.Equal(got, tt.want) || (err != nil) != (tt.want == nil) {
			t.Errorf("npmRoots of %s = %v, %v; want %v", tt.name, got, err, tt.want)
		}
	}
}

// prune drops an npm tool's ID its lock no longer has, and keeps one it has,
// without mistaking a crate's finding for the tool's.
func TestPrune_Npm(t *testing.T) {
	product := npmKind.product(prettier)
	doc := document(statement(ghsa1, product), statement(ghsa2, product))

	npm := judgedLocks{found: []lockFinding{{kind: npmKind, owner: prettier, id: ghsa1}}}
	crates := judgedLocks{found: []lockFinding{{kind: crateKind, owner: prettier, id: ghsa2}}}

	// While a package that some npm tool locks was not judged, either may still hold.
	unjudged := npm
	unjudged.unasked = []string{lockedNpm}

	passed := npm
	passed.elsewhere = []string{lockedNpm}

	for _, judged := range []judgedLocks{unjudged, passed} {
		changed, err := prune(doc, nil, map[lockKind]judgedLocks{npmKind: judged, crateKind: crates})
		if err != nil || changed {
			t.Fatalf("prune with a package not judged = %v, %v; want no change", changed, err)
		}
	}

	changed, err := prune(doc, nil, map[lockKind]judgedLocks{npmKind: npm, crateKind: crates})
	if err != nil || !changed {
		t.Fatalf("prune = %v, %v; want a change", changed, err)
	}

	if got := statementIDs(doc); !slices.Equal(got, []string{ghsa1 + " " + product}) {
		t.Errorf("prune left %v, want only %s of %s", got, ghsa1, product)
	}
}
