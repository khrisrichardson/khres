// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"slices"
	"strings"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/golang/vuln/pkg/prebuilt"
	"github.com/khrisrichardson/khres/modules/golang/vuln/pkg/vex"
	"github.com/khrisrichardson/khres/modules/google/osv.dev/pkg/osv"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome/control"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/advisories"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/hosts"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
	npmlock "github.com/khrisrichardson/khres/modules/npm/cli/pkg/lock"

	"dagger/vuln-validate/internal/dagger"
)

// The checks that Planted controls, by DAG link.
const (
	moduleCheck           = "dag://#VulnValidateGoModule.vulnerabilities"
	binaryCheck           = "dag://#VulnValidatePrebuiltPackage.vulnerabilities"
	acceptedBinariesCheck = "dag://#VulnValidate.acceptedBinaries"
	packagesCheck         = "dag://#VulnValidate.packages"
	cratesCheck           = "dag://#VulnValidate.crates"
	npmCheck              = "dag://#VulnValidate.npm"
)

const (
	plantedPins     = "pins.yaml"
	plantedDocument = "planted.openvex.json"
	// neverFixed is a version above any that fixes a vulnerability.
	neverFixed = "9999.0.0"
)

// A release's file with a Go binary, which never needs to move: it is scanned, not run.
// It has no symbols, so govulncheck takes it to reach every advisory of its Go.
const (
	releasedBinary = "shfmt_v3.12.0_linux_amd64"
	releasedTag    = "v3.12.0"
	releasedDigest = "d9fbb2a9c33d13f47e7618cf362a914d029d02a6df124064fff04fd688a745ea"
	releasedURL    = "https://github.com/mvdan/sh/releases/download/" + releasedTag + "/" +
		releasedBinary
)

// Two archives of a release, each with a Go binary: one for Linux in a .tar.gz, and one for
// Windows in a .zip, which says of no file that it is executable. They never need to move
// either.
const (
	archivedTag = "v1.7.7"
	archivedTar = "https://github.com/rhysd/actionlint/releases/download/" + archivedTag +
		"/actionlint_1.7.7_linux_amd64.tar.gz"
	archivedTarDigest = "023070a287cd8cccd71515fedc843f1985bf96c436b7effaecce67290e7e0757"
	archivedZipDigest = "7f12f1801bca3d480d67aaf7774f4c2a6359a3ca8eebe382c95c10c9704aa731"
)

// workspaceCheck is a check of a workspace.
type workspaceCheck func(context.Context, *dagger.Workspace) error

// on returns a run of check on a workspace that holds files, by their paths.
func (check workspaceCheck) on(files map[string]string) func(context.Context) error {
	dir := core.NewDirectory()
	for name, contents := range files {
		dir = dir.WithNewFile(name, contents)
	}

	return func(ctx context.Context) error { return check(ctx, dir.AsWorkspace()) }
}

// pinOf returns a pin of version, whose marker names purl. The marker is in two parts
// here, so that nothing that reads this repository's pins takes it for one.
func pinOf(purl, version string) string {
	return "PLANTED: " + version + " # " + "pin: " + purl + "\n"
}

// controls returns the controls of each check, given the planted database.
func controls(ctx context.Context, database *dagger.Directory) ([]control.Control, error) {
	// Every Go is above this one's fix, so nothing reaches its advisory.
	fixed, err := plantedAdvisory(plantedReached, "Getwd", "1.0.1")
	if err != nil {
		return nil, err
	}

	old := core.NewDirectory().WithNewFile(plantedReached+".json", fixed)
	v := &VulnValidate{Database: database}

	registries, err := registryControls(ctx, v)
	if err != nil {
		return nil, err
	}

	return slices.Concat(
		moduleControls(database, old), binaryControls(database, old),
		acceptedBinariesControls(v.AcceptedBinaries), packagesControls(v.Packages),
		cratesControls(v.Crates), npmControls(v.Npm), registries,
	), nil
}

// moduleControls returns the controls of the check of a Go module: database has the
// advisory the planted program reaches, and old has it as one long fixed.
func moduleControls(database, old *dagger.Directory) []control.Control {
	on := func(database *dagger.Directory) func(context.Context) error {
		return (&GoModule{Path: ".", Source: plantedSource(), Database: database}).Vulnerabilities
	}

	return []control.Control{
		{
			Check: moduleCheck, Input: "a program that calls a vulnerable function",
			Want: outcome.Findings, At: "go.mod", Says: plantedReached, Run: on(database),
		},
		{
			Check: moduleCheck, Input: "a program whose Go has the fix",
			Want: outcome.Clean, At: "example.com/planted", Run: on(old),
		},
		{
			Check: moduleCheck, Input: "a database that is not one",
			Want: outcome.CouldNotRun, Says: errNoDatabase.Error(), Run: on(core.NewDirectory()),
		},
	}
}

// binaryControls returns the controls of the check of a prebuilt package, given the
// databases moduleControls is.
func binaryControls(database, old *dagger.Directory) []control.Control {
	of := func(database *dagger.Directory, pin string) func(context.Context) error {
		return (&PrebuiltPackage{
			Purl: "pkg:github/planted/planted", Pinned: []string{pin}, Statements: "[]",
			Database: database,
		}).Vulnerabilities
	}
	on := func(database *dagger.Directory) func(context.Context) error {
		return of(database, releasedURL+"@sha256:"+releasedDigest)
	}

	at := binaryProduct(releasedBinary)

	return []control.Control{
		{
			Check: binaryCheck, Input: "a binary that reaches a vulnerability",
			Want: outcome.Findings, At: at, Says: ruleBinaryFixed, Run: on(database),
		},
		{
			Check: binaryCheck, Input: "a binary whose Go has the fix",
			Want: outcome.Clean, At: at, Run: on(old),
		},
		{
			Check: binaryCheck, Input: "a binary in a .tar.gz that reaches a vulnerability",
			Want: outcome.Clean, At: binaryProduct("actionlint"),
			Run: of(database, archivedTar+"@sha256:"+archivedTarDigest),
		},
		{
			Check: binaryCheck, Input: "a release's file of a kind that nothing unpacks",
			Want: outcome.CouldNotRun, Says: errUnreadable.Error(),
			Run: of(database, "https://github.com/planted/planted/releases/download/v1/a.deb"+
				"@sha256:"+releasedDigest),
		},
		{
			Check: binaryCheck, Input: "a database that is not one",
			Want: outcome.CouldNotRun, Says: errNoDatabase.Error(), Run: on(core.NewDirectory()),
		},
	}
}

// accepting returns an OpenVEX document that accepts the vulnerability id for product, as the
// workspace's list of what it accepts does.
func accepting(id, product string) string {
	return `{"@context": "https://openvex.dev/ns/v0.2.0", "@id": "https://example.com/planted",
"author": "planted", "tooling": "` + vex.KeptBy + `",
"timestamp": "2026-01-01T00:00:00Z", "version": 1, "statements": [
{"vulnerability": {"name": "` + id + `"}, "products": [{"@id": "` + product + `"}],
"status": "not_affected", "justification": "vulnerable_code_not_in_execute_path"}]}
`
}

// acceptedBinariesControls returns the controls of check, which reads what the
// workspace accepts for its prebuilt binaries.
func acceptedBinariesControls(check workspaceCheck) []control.Control {
	product := binaryProduct(releasedBinary)

	given := func(document string) func(context.Context) error {
		return check.on(map[string]string{
			plantedDocument: document,
			plantedPins: pinOf("pkg:github/mvdan/sh?file_name=shfmt_*_linux_amd64",
				releasedTag+"@sha256:"+releasedDigest),
		})
	}

	on := func(id, product string) func(context.Context) error {
		return given(accepting(id, product))
	}

	const other = "pkg:golang/planted"

	// Only a binary read out of the archive reaches what the statement accepts.
	archived := func(id, file, digest, name string) func(context.Context) error {
		return check.on(map[string]string{
			plantedDocument: accepting(id, binaryProduct(name)),
			plantedPins: pinOf("pkg:github/rhysd/actionlint?file_name="+file,
				archivedTag+"@sha256:"+digest),
		})
	}

	return []control.Control{
		{
			Check: acceptedBinariesCheck, Input: "a statement of what no binary reaches",
			Want: outcome.Findings, At: plantedDocument, Says: ruleAcceptanceOutlives,
			Run: on("GO-0000-0003", product),
		},
		{
			Check: acceptedBinariesCheck, Input: "a statement of what a binary reaches",
			Want: outcome.Clean, At: product, Run: on(plantedReached, product),
		},
		{
			Check: acceptedBinariesCheck, Input: "a statement of what a binary in a .tar.gz reaches",
			Want: outcome.Clean, At: binaryProduct("actionlint"),
			Run: archived(plantedReached, "actionlint_1.7.7_linux_amd64.tar.gz", archivedTarDigest,
				"actionlint"),
		},
		{
			Check: acceptedBinariesCheck, Input: "a statement of what one in a .zip for Windows reaches",
			Want: outcome.Clean, At: binaryProduct("actionlint.exe"),
			Run: archived(plantedReached, "actionlint_1.7.7_windows_amd64.zip", archivedZipDigest,
				"actionlint.exe"),
		},
		{
			Check: acceptedBinariesCheck, Input: "a workspace that pins no binary",
			Want: outcome.CouldNotRun, Says: prebuilt.Packages + " found nothing",
			Run: check.on(map[string]string{
				plantedDocument: accepting(plantedReached, product),
				plantedPins:     pinOf("pkg:cargo/planted", neverFixed),
			}),
		},
		{
			Check: acceptedBinariesCheck, Input: "a statement of another kind of package",
			Want: outcome.CouldNotRun, Says: "is no pkg:", Run: on(plantedReached, other),
		},
		{
			Check: acceptedBinariesCheck, Input: "such a statement in a document published for others",
			Want: outcome.Clean, At: product,
			Run: given(strings.Replace(accepting(plantedReached, other), vex.KeptBy, "planted", 1)),
		},
	}
}

// nextFixed is a version above neverFixed, which only planted advisories name.
const nextFixed = "9999.0.1"

// plantedIn returns a workspace's advisories.json that was asked about name, a package of
// ecosystem, of the source of advisories source, and has a vulnerability of it that nextFixed
// fixes. No database has one, so a check that finds it judged by the file. What rest adds to
// the section starts with a comma.
func plantedIn(source, ecosystem, name, rest string) string {
	return `{"asked": {"` + source + `": ["` + name + `"]}, "` + source + `": {"vulnerabilities": [
{"id": "PLANTED-0000-0001", "affected": [{
"package": {"ecosystem": "` + ecosystem + `", "name": "` + name + `"},
"ranges": [{"type": "SEMVER", "events": [{"introduced": "0"}, {"fixed": "` + nextFixed + `"}]}]}]}
]` + rest + `}}
`
}

// asMalicious returns planted, plantedIn's answer, with its record that of a malicious release,
// which no version fixes.
func asMalicious(planted string) string {
	return strings.NewReplacer("PLANTED-", "MAL-", `, {"fixed": "`+nextFixed+`"}`, "").Replace(planted)
}

// notAsked is an advisories.json that was asked about nothing, and saysNotAsked what a check
// that judges by it says.
const (
	notAsked     = "{}"
	saysNotAsked = "was not asked about"
)

// packagesControls returns the controls of check, which reads the pins of Wolfi
// packages.
func packagesControls(check workspaceCheck) []control.Control {
	const (
		name = "busybox"
		old  = "1.36.0-r0"
	)

	on := func(version string) func(context.Context) error {
		return check.on(map[string]string{plantedPins: pinOf("pkg:apk/wolfi/"+name, version)})
	}

	by := func(file string) func(context.Context) error {
		return check.on(map[string]string{
			plantedPins: pinOf("pkg:apk/wolfi/"+name, neverFixed+"-r0"), advisories.Recording: file,
		})
	}

	const recorded = `{"asked": {"wolfi": ["` + name + `"]}, "wolfi": {"packages": {"` + name +
		`": {"` + nextFixed + `-r0": ["PLANTED-0000-0001"]}}}}`

	return []control.Control{
		{
			Check: packagesCheck, Input: "a package with vulnerabilities since fixed",
			Want: outcome.Findings, At: wolfiPURL(name, old), Says: rulePackageFixed, Run: on(old),
		},
		{
			Check: packagesCheck, Input: "a package above every fix",
			Want: outcome.Clean, At: wolfiPURL(name, neverFixed+"-r0"), Run: on(neverFixed + "-r0"),
		},
		{
			Check: packagesCheck, Input: "a workspace that pins no Wolfi package",
			Want: outcome.CouldNotRun, Says: "no Wolfi package is pinned",
			Run: check.on(map[string]string{plantedPins: pinOf("pkg:cargo/planted", neverFixed)}),
		},
		{
			Check: packagesCheck, Input: "a package that advisories.json has a fix of",
			Want: outcome.Findings, At: wolfiPURL(name, neverFixed+"-r0"), Says: rulePackageFixed,
			Run: by(recorded),
		},
		{
			Check: packagesCheck, Input: "a package that advisories.json was not asked about",
			Want: outcome.CouldNotRun, Says: saysNotAsked, Run: by(notAsked),
		},
	}
}

// cratesControls returns the controls of check, which reads the pins of crates.
func cratesControls(check workspaceCheck) []control.Control {
	on := func(c pinnedCrate) func(context.Context) error {
		return check.on(map[string]string{plantedPins: pinOf("pkg:cargo/"+c.name, c.version)})
	}

	by := func(file string) func(context.Context) error {
		return check.on(map[string]string{
			plantedPins: pinOf("pkg:cargo/planted", neverFixed), advisories.Recording: file,
		})
	}

	recorded := plantedIn(cratesSource, osv.CratesIO, "locked",
		`, "locked": {"planted@`+neverFixed+`": {"locked": ["`+neverFixed+`"]}}`)

	// What cfg-if locks is a part of Rust's own library, by another name.
	clean := pinnedCrate{name: "cfg-if", version: "1.0.4"}

	return []control.Control{
		{
			Check: cratesCheck, Input: "a crate that locks a vulnerable dependency",
			Want: outcome.Findings, At: "pkg:cargo/ripgrep", Says: ruleLockFixed,
			Run: on(pinnedCrate{name: "ripgrep", version: "12.1.1"}),
		},
		{
			Check: cratesCheck, Input: "a crate that locks no vulnerable dependency",
			Want: outcome.Clean, At: cratePURL(clean), Run: on(clean),
		},
		{
			Check: cratesCheck, Input: "a version that crates.io does not have",
			Want: outcome.CouldNotRun, Says: "the index has no version",
			Run: on(pinnedCrate{name: clean.name, version: neverFixed}),
		},
		{
			Check: cratesCheck, Input: "a workspace that pins nothing",
			Want: outcome.CouldNotRun, Says: "nothing is pinned",
			Run: check.on(map[string]string{plantedPins: "PLANTED: " + neverFixed + "\n"}),
		},
		{
			Check: cratesCheck, Input: "a crate that locks what advisories.json has a fix of",
			Want: outcome.Findings, At: "pkg:cargo/planted", Says: ruleLockFixed, Run: by(recorded),
		},
		{
			Check: cratesCheck, Input: "a crate that locks a malicious release",
			Want: outcome.Findings, At: "pkg:cargo/planted", Says: ruleLockRefused,
			Run: by(asMalicious(recorded)),
		},
		{
			Check: cratesCheck, Input: "a crate that advisories.json was not asked about",
			Want: outcome.CouldNotRun, Says: saysNotAsked, Run: by(notAsked),
		},
	}
}

// plantedLock returns a package-lock.json, of lockVersion, that installs version of the package
// name.
func plantedLock(lockVersion, name, version string) string {
	return `{"lockfileVersion": ` + lockVersion + `, "packages": {
"": {"dependencies": {"` + name + `": "` + version + `"}},
"node_modules/` + name + `": {"version": "` + version + `"}}}
`
}

// npmControls returns the controls of check, which reads the locks of npm tools.
func npmControls(check workspaceCheck) []control.Control {
	const (
		name = "minimist"
		lock = "planted/" + npmlock.File
	)

	lockOf := func(lockVersion, version string) string {
		return plantedLock(lockVersion, name, version)
	}

	on := func(lockVersion, version string) func(context.Context) error {
		return check.on(map[string]string{lock: lockOf(lockVersion, version)})
	}

	by := func(file string) func(context.Context) error {
		return check.on(map[string]string{
			lock: lockOf("3", neverFixed), advisories.Recording: file,
		})
	}

	// from is of a second lock, of a version with a vulnerability, from another registry.
	from := func(says string) func(context.Context) error {
		return check.on(map[string]string{
			lock:                          lockOf("3", neverFixed),
			"planted/own/" + npmlock.File: lockOf("3", "0.0.8"),
			"planted/own/.npmrc":          "registry=https://npm.example.com/mirror/\n",
			policy.File:                   says,
		})
	}

	return []control.Control{
		{
			Check: npmCheck, Input: "a lock of another registry's package, of a public one's name",
			Want: outcome.Clean, At: lock, Run: from("packageRules: []\n"),
		},
		{
			Check: npmCheck, Input: "a lock of a package with a vulnerability, from a mirror",
			Want: outcome.Findings, At: "pkg:npm/" + name, Says: ruleLockFixed,
			Run: from("registryAliases: {npm.example.com/mirror: " + hosts.Npm + "}\n"),
		},
		{
			Check: npmCheck, Input: "a lock of another registry's packages alone",
			Want: outcome.CouldNotRun, Says: "nothing could be judged",
			Run: check.on(map[string]string{
				lock:             lockOf("3", neverFixed),
				"planted/.npmrc": "registry=https://npm.example.com/mirror/\n",
			}),
		},
		{
			Check: npmCheck, Input: "a workspace that locks no package",
			Want: outcome.CouldNotRun, Says: "no package is locked",
			Run: check.on(map[string]string{plantedPins: pinOf("pkg:cargo/planted", neverFixed)}),
		},
		{
			Check: npmCheck, Input: "a development package with a vulnerability since fixed",
			Want: outcome.Findings, At: "pkg:npm/" + name, Says: ruleLockFixed,
			Run: check.on(map[string]string{
				lock: strings.Replace(lockOf("3", "0.0.8"), "dependencies", "devDependencies", 1),
				// One that locks nothing keeps no other from being judged.
				"planted/bare/" + npmlock.File: `{"lockfileVersion": 3, "packages": {"": {}}}`,
			}),
		},
		{
			Check: npmCheck, Input: "a lock of a package with a vulnerability since fixed",
			Want: outcome.Findings, At: "pkg:npm/" + name, Says: ruleLockFixed, Run: on("3", "0.0.8"),
		},
		{
			Check: npmCheck, Input: "a lock of a package above every fix",
			Want: outcome.Clean, At: lock, Run: on("3", neverFixed),
		},
		{
			Check: npmCheck, Input: "a lock of a version that npm no longer writes",
			Want: outcome.CouldNotRun, Says: "the lock is of lockfile version 1",
			Run: on("1", neverFixed),
		},
		{
			Check: npmCheck, Input: "a lock of a package that advisories.json has a fix of",
			Want: outcome.Findings, At: "pkg:npm/" + name, Says: ruleLockFixed,
			Run: by(plantedIn(npmSource, osv.Npm, name, "")),
		},
		{
			Check: npmCheck, Input: "a lock of a malicious release",
			Want: outcome.Findings, At: "pkg:npm/" + name, Says: ruleLockRefused,
			Run: by(asMalicious(plantedIn(npmSource, osv.Npm, name, ""))),
		},
		{
			Check: npmCheck, Input: "a lock of a package that advisories.json was not asked about",
			Want: outcome.CouldNotRun, Says: saysNotAsked, Run: by(notAsked),
		},
	}
}
