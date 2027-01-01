// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome/control"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/hosts"

	"dagger/pins/behind"
	"dagger/pins/floors"
	"dagger/pins/updates"
)

// The checks that Planted controls, by DAG link.
const (
	advisoriesAgeCheck = "dag://#Pins.advisoriesAge"
	heldFixesCheck     = "dag://#Pins.heldFixes"
	markersCheck       = "dag://#Pins.markers"
	updatePolicyCheck  = "dag://#Pins.updatePolicy"
)

// Planted fails when a check of this module misses a planted problem.
//
// It fails too when held-fixes reports a fix that no rule keeps out, when update-policy
// reports a rule that a pin matches, when advisories-age reports new advisories, or when one
// of them passes a workspace it cannot judge.
//
// This workspace keeps no fix out, so held-fixes passes here whether it can find one or
// not. So this runs it on planted workspaces, by planted advisories: a pin below its fix
// with no rule, with one of each kind, and with a rule on another pin that the fix would
// move. In some that pin is a client that stays behind its server. Some have a second
// vulnerability that no version fixes, or a release that a vulnerability names. Two have
// no advisories, or none of a pin, and two have a pin that no source of advisories
// reads.
//
// Update-policy runs on a pin with a rule that names it, with one that misspells it and
// with no policy, and on a client behind its server, one ahead of it and one whose server
// nothing pins. Advisories-age runs on advisories of 13 and of 15 days ago, and markers on
// a marker that is read, on one beside no value, on one in a file of a kind that isn't read
// and on none. Planted does not read the workspace.
//
// Its receipt examines each check, and finds each control that did not end as it must.
// +check
func (*Pins) Planted(ctx context.Context) error {
	version, err := module.Version(ctx)

	return control.Check(ctx, "pins planted", version, err,
		slices.Concat(advisoriesAgeControls(), advisoriesEditedControls(), heldFixesControls(),
			markersControls(), updatePolicyControls())...)
}

// The files of the planted workspaces, and the packages they pin: widget, whose fix needs
// a newer gadget, git, from Wolfi, an npm package and a crate.
const (
	plantedMod    = "a/go.mod"
	plantedReader = "b/go.mod"
	plantedWolfi  = "c/pinned.go"

	plantedNodeFile = "f/env.yaml"
	plantedRustFile = "g/env.yaml"

	plantedServerFile = "h/server.yaml"

	plantedWidget = "pkg:golang/example.com/widget"
	plantedGadget = "pkg:golang/example.com/gadget"
	plantedGit    = "pkg:apk/wolfi/git"
	plantedNpm    = "pkg:npm/%40example/widget"
	plantedCrate  = "pkg:cargo/widget"

	// plantedBehind is the statement that gadget is a client of the planted server.
	plantedBehind = plantedGadget + "@0.{{minor}} pkg:github/example/server"
)

// plantedAdvisories are advisories of the planted pins, as advisories.json has them.
const plantedAdvisories = `{
  "asked": {
    "cargo": ["widget"],
    "go": ["example.com/gadget", "example.com/widget"],
    "npm": ["@example/widget"],
    "wolfi": ["git"]
  },
  "go": {
    "vulnerabilities": [{
      "id": "GO-0000-0001",
      "affected": [{
        "package": {"ecosystem": "Go", "name": "example.com/widget"},
        "ranges": [{"type": "SEMVER", "events": [{"introduced": "0"}, {"fixed": "1.2.0"}]}]
      }]
    }],
    "releases": {
      "example.com/widget@v1.2.0": {"example.com/gadget": "v0.5.0"},
      "example.com/gadget@v0.5.0": {}
    }
  },
  "cargo": {"vulnerabilities": [{
    "id": "RUSTSEC-0000-0001",
    "affected": [{
      "package": {"ecosystem": "crates.io", "name": "widget"},
      "ranges": [{"type": "SEMVER", "events": [{"introduced": "0"}, {"fixed": "1.2.0"}]}]
    }]
  }]},
  "npm": {"vulnerabilities": [{
    "id": "GHSA-0000-0000-0001",
    "affected": [{
      "package": {"ecosystem": "npm", "name": "@example/widget"},
      "ranges": [{"type": "SEMVER", "events": [{"introduced": "0"}, {"fixed": "1.2.0"}]}]
    }]
  }]},
  "wolfi": {"packages": {"git": {"2.50.0-r1": ["CVE-0000-0001"]}}}
}`

// plantedChecksum is a checksum of no release.
const plantedChecksum = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

// The parts of plantedAdvisories that name the vulnerability of the npm package and of the
// crate, and what each is with a second one that no version fixes.
const (
	npmVulnerability   = `"npm": {"vulnerabilities": [`
	crateVulnerability = `"cargo": {"vulnerabilities": [`
	goVulnerability    = `"go": {
    "vulnerabilities": [`
)

// besides returns plantedAdvisories with a second vulnerability of name, a package of
// ecosystem, whose vulnerabilities start with start: it affects every version, or the one
// that says states.
func besides(start, ecosystem, name, says string) string {
	return strings.Replace(plantedAdvisories, start, start+`{
      "id": "PLANTED-0000-0002",
      "affected": [{"package": {"ecosystem": "`+ecosystem+`", "name": "`+name+`"}, `+says+`}]
    }, `, 1)
}

// What a planted vulnerability with no fix affects: every version, the pinned one alone, the
// fix of another alone, or each from between the two.
const (
	affectsAll = `"ranges": [{"type": "SEMVER", "events": [{"introduced": "0"}]}]`
	affectsOne = `"versions": ["1.0.0"]`
	affectsFix = `"versions": ["1.2.0"]`
	affectsNew = `"ranges": [{"type": "SEMVER", "events": [{"introduced": "1.1.0"}]}]`
)

// plantedPins are the files of a workspace with a pin below its fix in a go.mod and in a
// pinned.go, and a second module that reads the first from its directory.
var plantedPins = map[string]string{
	plantedMod: "module example.com/a\n\ngo 1.27\n\n" +
		"require (\n\texample.com/gadget v0.4.0\n\texample.com/widget v1.0.0\n)\n",
	plantedReader: "module example.com/b\n\ngo 1.27\n\n" +
		"require (\n\texample.com/a v0.0.0\n\texample.com/widget v1.2.0\n" +
		"\texample.com/gadget v0.4.0 // indirect\n)\n\nreplace example.com/a => ../a\n",
	plantedWolfi: "package main\n\nconst gitPin = \"2.50.0-r0\" // pin: " + plantedGit + "\n",
}

// plantedAlone is a workspace whose one pin has no source of advisories, and plantedMixed
// the same pin beside plantedPins. plantedEmpty is one whose go.mod
// requires nothing, plantedNodes, plantedRusts and plantedTools each one
// whose pin of an npm package, a crate or a Wolfi package only a marker names, and
// plantedLists one that lists the Wolfi package with its version.
var (
	plantedAlone = map[string]string{"d/env.yaml": "widget: v1.0.0 # pin: pkg:github/example/widget\n"}
	plantedMixed = merged(plantedPins, plantedAlone)
	plantedEmpty = map[string]string{plantedMod: "module example.com/a\n\ngo 1.27\n"}
	plantedNodes = plantedNodeOf("1.0.0")
	plantedRusts = map[string]string{plantedRustFile: "widget: 1.0.0 # pin: " + plantedCrate + "\n"}
	plantedLists = map[string]string{"h/packages.yaml": "- git=2.50.0-r0 # pin: " + plantedGit + "\n"}
	plantedTools = map[string]string{"e/tools.yaml": "git: 2.50.0-r0 # pin: " + plantedGit + "\n"}
)

// plantedMirrored is plantedNodes with the package from another registry than npm's, and
// plantedMirror the part of a policy that says it is a mirror of npm's.
var plantedMirrored = map[string]string{plantedNodeFile: "widget: 1.0.0 # pin: " + plantedNpm +
	"?repository_url=https://npm.example.com/remote\n"}

const plantedMirror = "registryAliases:\n  npm.example.com/remote: " + hosts.Npm + "\n"

// plantedMalicious are advisories of a release of the npm package that a record names alone.
var plantedMalicious = `{"asked": {"npm": ["@example/widget"]}, "npm": {"vulnerabilities": [{
  "id": "MAL-0000-0001",
  "affected": [{"package": {"ecosystem": "npm", "name": "@example/widget"}, ` + affectsOne + `}]
}]}}`

// plantedCandidate is plantedAdvisories with a pre-release for each fix.
var plantedCandidate = strings.ReplaceAll(plantedAdvisories, "1.2.0", "1.2.0-rc.1")

// plantedNodeOf returns the files of a workspace that pins the npm package to value.
func plantedNodeOf(value string) map[string]string {
	return map[string]string{plantedNodeFile: "widget: " + value + " # pin: " + plantedNpm + "\n"}
}

// merged returns the files of both workspaces.
func merged(a, b map[string]string) map[string]string {
	files := maps.Clone(a)
	maps.Copy(files, b)

	return files
}

// advisoriesAgeControls returns the controls of AdvisoriesAge.
func advisoriesAgeControls() []control.Control {
	on := func(record string) func(context.Context) error {
		dir := core.NewDirectory().WithNewFile(floors.File, record)

		return func(ctx context.Context) error {
			return advisoriesAge(ctx, treedirectory.Tree{Directory: dir}, time.Now())
		}
	}

	ago := func(days int) string {
		return `{"askedOn": "` + time.Now().UTC().AddDate(0, 0, -days).Format(time.DateOnly) + `"}`
	}

	return []control.Control{
		{
			Check: advisoriesAgeCheck, Input: "advisories of 15 days ago",
			Want: outcome.Findings, At: floors.File, Says: oldAdvisoriesRule,
			Run: on(ago(oldestAdvisories + 1)),
		},
		{
			// Not 14, since the day can end between here and the check.
			Check: advisoriesAgeCheck, Input: "advisories of 13 days ago",
			Want: outcome.Clean, At: floors.File, Run: on(ago(oldestAdvisories - 1)),
		},
		{
			Check: advisoriesAgeCheck, Input: "advisories that do not say when they were written",
			Want: outcome.CouldNotRun, Says: "does not say when it was written", Run: on("{}"),
		},
	}
}

// markersControls returns the controls of Markers.
func markersControls() []control.Control {
	const mark = "# pin: " + plantedNpm + "\n"

	on := func(file, contents string) func(context.Context) error {
		dir := core.NewDirectory().WithNewFile(file, contents)

		return func(ctx context.Context) error {
			return markers(ctx, treedirectory.Tree{Directory: dir})
		}
	}

	return []control.Control{
		{
			Check: markersCheck, Input: "a marker beside a value",
			Want: outcome.Clean, At: plantedNodeFile, Run: on(plantedNodeFile, "A: 1.0.0 "+mark),
		},
		{
			Check: markersCheck, Input: "a marker beside no value",
			Want: outcome.Findings, At: plantedNodeFile, Says: unreadMarkerRule,
			Run: on(plantedNodeFile, mark+"A: 1.0.0\n"),
		},
		{
			Check: markersCheck, Input: "a marker in a kind of file that is not read",
			Want: outcome.Findings, At: "i/tool", Says: unreadMarkerRule,
			Run: on("i/tool", "A=1.0.0 "+mark),
		},
		{
			Check: markersCheck, Input: "a workspace with no marker",
			Want: outcome.CouldNotRun, Says: "examined nothing", Run: on("i/tool", "A=1.0.0\n"),
		},
	}
}

// heldFixesControls returns the controls of HeldFixes.
func heldFixesControls() []control.Control {
	const (
		rules    = "packageRules:\n- description: planted\n"
		below    = "  allowedVersions: \"< 1.1.0\"\n"
		approval = "  dependencyDashboardApproval: true\n"
		disabled = "  enabled: false\n"

		anyVersion = "  allowedVersions: \"*\"\n"
	)

	of := func(purl string) string { return rules + "  matchDepNames: [" + purl + "]\n" }

	held := func(input, at, policy string) control.Control {
		return control.Control{
			Check: heldFixesCheck, Input: input,
			Want: outcome.Findings, At: at, Says: heldFixRule,
			Run: heldFixesOn(policy, plantedAdvisories),
		}
	}

	return []control.Control{
		{
			Check: heldFixesCheck, Input: "a pin below its fix that no rule is about",
			Want: outcome.Clean, At: plantedMod,
			Run: heldFixesOn(of("pkg:npm/widget")+below, plantedAdvisories),
		},
		held("a range that leaves the fix out", plantedMod, of(plantedWidget)+below),
		held("a pin that waits for approval", plantedMod, of(plantedWidget)+approval),
		held("a pin that something else moves", plantedMod, of(plantedWidget)+disabled),
		held("a fix that moves another pin past its range", plantedMod,
			of(plantedGadget)+"  allowedVersions: \"< 0.5.0\"\n"),
		held("a fix that moves a pin of a module that reads this one", plantedMod,
			rules+"  matchFileNames: ["+plantedReader+"]\n"+approval),
		held("a Wolfi pin that waits for approval", plantedWolfi, of(plantedGit)+approval),
		held("a Wolfi pin with a range", plantedWolfi, of(plantedGit)+"  allowedVersions: \"< 3.0.0\"\n"),
		{
			Check: heldFixesCheck, Input: "a client with no rule of its own, whose fix is within its " +
				"server's version but across a minor release",
			Want: outcome.Findings, At: plantedMod, Says: heldFixRule,
			Run: heldFixesBehind("1.5.2", ""),
		},
		{
			Check: heldFixesCheck, Input: "such a client, that a rule lets move to any version",
			Want: outcome.Clean, At: plantedMod,
			Run: heldFixesBehind("1.5.2", of(plantedGadget)+anyVersion),
		},
		{
			Check: heldFixesCheck, Input: "a client that a rule lets move, whose fix is ahead of its server",
			Want: outcome.Findings, At: plantedMod, Says: heldFixRule,
			Run: heldFixesBehind("1.4.2", of(plantedGadget)+anyVersion),
		},
		{
			Check: heldFixesCheck, Input: "a Wolfi pin in another YAML file, named by a marker alone",
			Want: outcome.Findings, At: "e/tools.yaml", Says: heldFixRule,
			Run: heldFixesOf(plantedTools, of(plantedGit)+approval, plantedAdvisories),
		},
		{
			Check: heldFixesCheck, Input: "a Wolfi pin in a list, as package=version",
			Want: outcome.Findings, At: "h/packages.yaml", Says: heldFixRule,
			Run: heldFixesOf(plantedLists, of(plantedGit)+approval, plantedAdvisories),
		},
		{
			Check: heldFixesCheck, Input: "an npm package that waits for approval",
			Want: outcome.Findings, At: plantedNodeFile, Says: heldFixRule,
			Run: heldFixesOf(plantedNodes, of(plantedNpm)+approval, plantedAdvisories),
		},
		{
			Check: heldFixesCheck, Input: "an npm package of a named mirror that waits for approval",
			Want: outcome.Findings, At: plantedNodeFile, Says: heldFixRule,
			Run: heldFixesOf(plantedMirrored, plantedMirror+of(plantedNpm)+approval,
				plantedAdvisories),
		},
		{
			Check: heldFixesCheck, Input: "an npm package of a named mirror, with no rule",
			Want: outcome.Clean, At: plantedNodeFile,
			Run: heldFixesOf(plantedMirrored, plantedMirror, plantedAdvisories),
		},
		{
			Check: heldFixesCheck, Input: "an npm package of a registry that nothing names a mirror",
			Want: outcome.CouldNotRun, Says: "advisories reads: 1 pkg:npm of another registry",
			Run: heldFixesOf(plantedMirrored, "", plantedAdvisories),
		},
		{
			Check: heldFixesCheck, Input: "a crate that waits for approval",
			Want: outcome.Findings, At: plantedRustFile, Says: heldFixRule,
			Run: heldFixesOf(plantedRusts, of(plantedCrate)+approval, plantedAdvisories),
		},
		{
			Check: heldFixesCheck, Input: "an npm package that waits, with a second " +
				"vulnerability that no version fixes",
			Want: outcome.Findings, At: plantedNodeFile, Says: heldFixRule,
			Run: heldFixesOf(plantedNodes, of(plantedNpm)+approval,
				besides(npmVulnerability, "npm", "@example/widget", affectsAll)),
		},
		{
			Check: heldFixesCheck, Input: "a crate that waits, with such a second one",
			Want: outcome.Findings, At: plantedRustFile, Says: heldFixRule,
			Run: heldFixesOf(plantedRusts, of(plantedCrate)+approval,
				besides(crateVulnerability, "crates.io", "widget", affectsAll)),
		},
		{
			Check: heldFixesCheck, Input: "a Go module that waits, with such a second one",
			Want: outcome.Findings, At: plantedMod, Says: heldFixRule,
			Run: heldFixesOn(of(plantedWidget)+approval,
				besides(goVulnerability, "Go", "example.com/widget", affectsAll)),
		},
		{
			Check: heldFixesCheck, Input: "a version that a vulnerability names, with no fix",
			Want: outcome.Findings, At: plantedNodeFile, Says: namedVersionRule,
			Run: heldFixesOf(plantedNodes, "", plantedMalicious),
		},
		{
			Check: heldFixesCheck, Input: "a version so named, below the fix of another",
			Want: outcome.Clean, At: plantedNodeFile,
			Run: heldFixesOf(plantedNodes, "",
				besides(npmVulnerability, "npm", "@example/widget", affectsOne)),
		},
		{
			Check: heldFixesCheck, Input: "a pin whose fix is a version so named",
			Want: outcome.Findings, At: plantedNodeFile, Says: heldFixRule,
			Run: heldFixesOf(plantedNodes, "",
				besides(npmVulnerability, "npm", "@example/widget", affectsFix)),
		},
		{
			Check: heldFixesCheck, Input: "a Go module whose fix is a version so named",
			Want: outcome.Findings, At: plantedMod, Says: heldFixRule,
			Run: heldFixesOn("", besides(goVulnerability, "Go", "example.com/widget", affectsFix)),
		},
		{
			Check: heldFixesCheck, Input: "a pin below its fix, with a checksum",
			Want: outcome.Findings, At: plantedNodeFile, Says: heldFixRule,
			Run: heldFixesOf(plantedNodeOf("1.0.0@sha256:"+plantedChecksum), "",
				plantedAdvisories),
		},
		{
			Check: heldFixesCheck, Input: "a release of npm that only a pre-release fixes",
			Want: outcome.Findings, At: plantedNodeFile, Says: heldFixRule,
			Run: heldFixesOf(plantedNodes, "", plantedCandidate),
		},
		{
			Check: heldFixesCheck, Input: "a crate that only a pre-release fixes",
			Want: outcome.Findings, At: plantedRustFile, Says: heldFixRule,
			Run: heldFixesOf(plantedRusts, "", plantedCandidate),
		},
		{
			Check: heldFixesCheck, Input: "a Go module that only a pre-release fixes",
			Want: outcome.Findings, At: plantedMod, Says: heldFixRule,
			Run: heldFixesOn("", plantedCandidate),
		},
		{
			Check: heldFixesCheck, Input: "a pre-release that a rule takes",
			Want: outcome.Clean, At: plantedNodeFile,
			Run: heldFixesOf(plantedNodes, of(plantedNpm)+"  ignoreUnstable: false\n",
				plantedCandidate),
		},
		{
			Check: heldFixesCheck, Input: "an npm package pinned to a tag",
			Want: outcome.CouldNotRun, Says: plantedNodeFile + `: line 1: @example/widget: "latest" is not`,
			Run: heldFixesOf(plantedNodeOf("latest"), "", plantedAdvisories),
		},
		{
			Check: heldFixesCheck, Input: "a judged pin beside one with no source of advisories",
			Want: outcome.Clean, At: plantedMod,
			Run: heldFixesOf(plantedMixed, "", plantedAdvisories),
		},
		{
			Check: heldFixesCheck, Input: "a pin with no source of advisories, alone",
			Want: outcome.CouldNotRun, Says: "nothing was judged: pins that no source of " +
				"advisories reads: 1 pkg:github",
			Run: heldFixesOf(plantedAlone, "", plantedAdvisories),
		},
		{
			Check: heldFixesCheck, Input: "such a pin beside a go.mod that requires nothing",
			Want: outcome.CouldNotRun, Says: "successfully: nothing was judged: pins that no " +
				"source of advisories reads: 1 pkg:github",
			Run: heldFixesOf(merged(plantedEmpty, plantedAlone), "", plantedAdvisories),
		},
		{
			Check: heldFixesCheck, Input: "a go.mod that requires nothing, alone",
			Want: outcome.Clean, At: plantedMod,
			Run: heldFixesOf(plantedEmpty, "", plantedAdvisories),
		},
		{
			Check: heldFixesCheck, Input: "a policy that cannot be read",
			Want: outcome.CouldNotRun, Says: updates.File,
			Run: heldFixesOn("packageRules: 1\n", plantedAdvisories),
		},
		{
			Check: heldFixesCheck, Input: "advisories that cannot be read",
			Want: outcome.CouldNotRun, Says: "parse the advisories",
			Run: heldFixesOn("", "{"),
		},
		{
			Check: heldFixesCheck, Input: "a workspace with no advisories",
			Want: outcome.CouldNotRun, Says: "there is no " + floors.File,
			Run: heldFixesOn("", ""),
		},
		{
			Check: heldFixesCheck, Input: "a pin that the advisories were not asked about",
			Want: outcome.CouldNotRun, Says: "not asked about: go example.com/gadget;",
			Run: heldFixesOn("", strings.Replace(
				plantedAdvisories, `"example.com/gadget", `, "", 1)),
		},
	}
}

// heldFixesOn returns a run of HeldFixes on a workspace of the planted pins with policy
// as its update policy and record, when there is one, as its advisories.
func heldFixesOn(policy, record string) func(context.Context) error {
	return heldFixesOf(plantedPins, policy, record)
}

// heldFixesOf returns what heldFixesOn does, on a workspace of files.
func heldFixesOf(files map[string]string, policy, record string) func(context.Context) error {
	dir := core.NewDirectory().WithNewFile(updates.File, policy)
	for name, contents := range files {
		dir = dir.WithNewFile(name, contents)
	}

	if record != "" {
		dir = dir.WithNewFile(floors.File, record)
	}

	return func(ctx context.Context) error {
		return heldFixes(ctx, treedirectory.Tree{Directory: dir})
	}
}

// heldFixesBehind returns what heldFixesOn does, where gadget is a client of a server at
// version: by the rules of earlier, then those that ServerVersions writes.
func heldFixesBehind(version, earlier string) func(context.Context) error {
	return func(ctx context.Context) error {
		files := merged(plantedPins, map[string]string{
			plantedServerFile: "server: " + version + " # pin: pkg:github/example/server\n",
		})

		written, err := behindServer(ctx, files, earlier)
		if err != nil {
			return err
		}

		return heldFixesOf(files, written, plantedAdvisories)(ctx)
	}
}

// behindServer returns the update policy that states the rules of earlier, then those that
// ServerVersions writes for files, where gadget is a client of the server.
func behindServer(
	ctx context.Context, files map[string]string, earlier string,
) (string, error) {
	if earlier == "" {
		earlier = "packageRules:\n"
	}

	source := tree.Files(merged(files, map[string]string{
		updates.File: earlier + "# BEGIN " + behind.Region + "\n# END " + behind.Region + "\n",
	}))

	edits, err := behind.Rules(ctx, source, []string{plantedBehind})
	if err != nil {
		return "", err
	}

	if len(edits) != 1 {
		return "", fmt.Errorf("%d edits of the planted policy, want 1", len(edits))
	}

	return edits[0].Contents, nil
}

// updatePolicyControls returns the controls of UpdatePolicy.
func updatePolicyControls() []control.Control {
	on := func(files map[string]string, clients ...string) func(context.Context) error {
		dir := core.NewDirectory()
		for name, contents := range merged(plantedAlone, files) {
			dir = dir.WithNewFile(name, contents)
		}

		return func(ctx context.Context) error {
			return updatePolicy(ctx, treedirectory.Tree{Directory: dir}, clients)
		}
	}

	naming := func(purl string) func(context.Context) error {
		return on(map[string]string{updates.File: "packageRules:\n- description: planted\n" +
			"  matchDepNames: [" + purl + "]\n  allowedVersions: \"< 1.1.0\"\n"})
	}

	// client returns a run on a go.mod that requires gadget as requires has it, whose server
	// is at 1.4.2, by a policy that allows gadget allowed.
	client := func(requires, allowed string, clients ...string) func(context.Context) error {
		return on(map[string]string{
			plantedMod: "module example.com/a\n\ngo 1.27\n\nrequire example.com/gadget " +
				requires + "\n",
			plantedServerFile: "server: 1.4.2 # pin: pkg:github/example/server\n",
			updates.File: "packageRules:\n- description: planted\n  matchDepNames: [" +
				plantedGadget + "]\n  allowedVersions: \"" + allowed + "\"\n",
		}, clients...)
	}

	const allowed = "<0.5.0"

	return []control.Control{
		{
			Check: updatePolicyCheck, Input: "a client at its server's minor release",
			Want: outcome.Clean, At: plantedMod, Run: client("v0.4.9", allowed, plantedBehind),
		},
		{
			Check: updatePolicyCheck, Input: "a client ahead of its server",
			Want: outcome.Findings, At: plantedMod, Says: clientAheadRule,
			Run: client("v0.5.0", allowed, plantedBehind),
		},
		{
			Check: updatePolicyCheck, Input: "a client that another requirement brings in ahead",
			Want: outcome.Findings, At: plantedMod, Says: clientAheadRule,
			Run: client("v0.5.0 // indirect", allowed, plantedBehind),
		},
		{
			Check: updatePolicyCheck, Input: "a client that a replace directive puts ahead",
			Want: outcome.Findings, At: plantedMod, Says: clientAheadRule,
			Run: client("v0.4.0\n\nreplace example.com/gadget => example.com/gadget v0.5.0",
				allowed, plantedBehind),
		},
		{
			Check: updatePolicyCheck, Input: "a client with no version to move to",
			Want: outcome.Findings, At: updates.File, Says: clientNowhereRule,
			Run: client("v0.4.0", ">=0.6.0 <0.5.0", plantedBehind),
		},
		{
			Check: updatePolicyCheck, Input: "a client whose server no pin is of",
			Want: outcome.CouldNotRun, Says: "is of the server",
			Run: client("v0.4.0", allowed, plantedGadget+"@0.{{minor}} pkg:github/example/other"),
		},
		{
			Check: updatePolicyCheck, Input: "a rule that misspells a pin",
			Want: outcome.Findings, At: updates.File, Says: updatePolicyRule,
			Run: naming("pkg:github/example/wigdet"),
		},
		{
			Check: updatePolicyCheck, Input: "a rule that names a pin",
			Want: outcome.Clean, At: updates.File, Run: naming("pkg:github/example/widget"),
		},
		{
			Check: updatePolicyCheck, Input: "a rule that names an indirect requirement",
			Want: outcome.Clean, At: updates.File, Run: on(map[string]string{
				plantedMod: "module example.com/a\n\ngo 1.27\n\n" +
					"require example.com/gadget v0.4.0 // indirect\n",
				updates.File: "packageRules:\n- description: planted\n  matchDepNames: [" +
					plantedGadget + "]\n  allowedVersions: \"< 1.1.0\"\n",
			}),
		},
		{
			Check: updatePolicyCheck, Input: "a workspace with no policy",
			Want: outcome.CouldNotRun, Says: updates.File, Run: on(nil),
		},
	}
}
