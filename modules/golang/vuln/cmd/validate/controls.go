// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"slices"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome/control"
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
func controls(database *dagger.Directory) ([]control.Control, error) {
	// Every Go is above this one's fix, so nothing reaches its advisory.
	fixed, err := plantedAdvisory(plantedReached, "Getwd", "1.0.1")
	if err != nil {
		return nil, err
	}

	old := core.NewDirectory().WithNewFile(plantedReached+".json", fixed)
	v := &VulnValidate{Database: database}

	return slices.Concat(
		moduleControls(database, old), binaryControls(database, old),
		acceptedBinariesControls(v.AcceptedBinaries), packagesControls(v.Packages),
		cratesControls(v.Crates), npmControls(v.Npm),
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
	on := func(database *dagger.Directory) func(context.Context) error {
		return (&PrebuiltPackage{
			Purl:       "pkg:github/mvdan/sh",
			Pinned:     []string{releasedURL + "@sha256:" + releasedDigest},
			Statements: "[]", Database: database,
		}).Vulnerabilities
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
			Check: binaryCheck, Input: "a database that is not one",
			Want: outcome.CouldNotRun, Says: errNoDatabase.Error(), Run: on(core.NewDirectory()),
		},
	}
}

// accepting returns an OpenVEX document that accepts the vulnerability id for product.
func accepting(id, product string) string {
	return `{"@context": "https://openvex.dev/ns/v0.2.0", "@id": "https://example.com/planted",
"author": "planted", "timestamp": "2026-01-01T00:00:00Z", "version": 1, "statements": [
{"vulnerability": {"name": "` + id + `"}, "products": [{"@id": "` + product + `"}],
"status": "not_affected", "justification": "vulnerable_code_not_in_execute_path"}]}
`
}

// acceptedBinariesControls returns the controls of check, which reads what the
// workspace accepts for its prebuilt binaries.
func acceptedBinariesControls(check workspaceCheck) []control.Control {
	product := binaryProduct(releasedBinary)

	on := func(id, product string) func(context.Context) error {
		return check.on(map[string]string{
			plantedDocument: accepting(id, product),
			plantedPins: pinOf("pkg:github/mvdan/sh?file_name=shfmt_*_linux_amd64",
				releasedTag+"@sha256:"+releasedDigest),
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
			Check: acceptedBinariesCheck, Input: "a statement of another kind of package",
			Want: outcome.CouldNotRun, Says: "is no pkg:", Run: on(plantedReached, "pkg:golang/planted"),
		},
	}
}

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
	}
}

// cratesControls returns the controls of check, which reads the pins of crates.
func cratesControls(check workspaceCheck) []control.Control {
	on := func(c pinnedCrate) func(context.Context) error {
		return check.on(map[string]string{plantedPins: pinOf("pkg:cargo/"+c.name, c.version)})
	}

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
	}
}

// npmControls returns the controls of check, which reads the locks of npm tools.
func npmControls(check workspaceCheck) []control.Control {
	const (
		name = "minimist"
		lock = "planted/" + npmlock.File
	)

	on := func(lockVersion, version string) func(context.Context) error {
		return check.on(map[string]string{
			lock: `{"lockfileVersion": ` + lockVersion + `, "packages": {
"": {"dependencies": {"` + name + `": "` + version + `"}},
"node_modules/` + name + `": {"version": "` + version + `"}}}
`,
		})
	}

	return []control.Control{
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
	}
}
