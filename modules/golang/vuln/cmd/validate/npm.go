// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/module"
	"github.com/khrisrichardson/khres/modules/golang/vuln/pkg/vex"
	"github.com/khrisrichardson/khres/modules/google/osv.dev/pkg/osv"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/advisories"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/advisories/marked"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/hosts"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
	npmlock "github.com/khrisrichardson/khres/modules/npm/cli/pkg/lock"

	"dagger/vuln-validate/internal/dagger"
)

// npmFiles is what Npm reads: any OpenVEX documents, which accept
// vulnerabilities, the npm tools' locks, the registries that .npmrc files and the update
// policy name, and the workspace's advisories, or, with none, osv.dev, which changes with no
// change here.
var npmFiles = declaration.Files{
	Inputs: slices.Concat(
		[]string{vex.OptionalDocuments, advisories.Recording, policy.File}, npmlock.Files),
	Network: true,
}

// Npm fails when an npm tool locks a malicious release or a version that a later one fixes.
//
// A known vulnerability in such a package, or the record of such a release, fails unless
// an OpenVEX statement of the workspace accepts it for that tool: that a package the
// tool's package-lock.json installs at its root, as pkg:npm/<name>, is not_affected,
// with why.
//
// An npm tool installs exactly what its package-lock.json locks, so Npm judges each
// version locked from npm's own registry, or from a mirror of it that registryAliases of
// update-policy.yaml names, by the package's own name. A package from any other registry
// or host may share its name with a public one, so no public database is asked about it
// and a note names it as not judged. The workspace's advisories.json says which
// vulnerabilities affect a package, and Npm reads no network. A package that the file was
// not asked about ends it as could not run. Without the file it asks osv.dev. A
// malicious release fails, fixed or not. A vulnerability no version fixes yet does not fail,
// and a note names it. One a later version fixes clears when the tool's
// module's overrides generator, which the weekly upgrade runs, overrides the version with
// its fix, and its lock follows. A nightly run that fails here starts that upgrade early.
// An accepted vulnerability fails once the tool's lock no longer has it, unless a package
// was not judged, so the statements never outlive their findings.
//
// Its receipt examines each package-lock.json, and finds each package with
// vulnerabilities no statement accepts, and each statement that accepts what
// no lock has or gives no reason. A note says which day advisories.json was written.
// +check
// +cache="24h"
func (*VulnValidate) Npm(ctx context.Context, ws *dagger.Workspace) error {
	version, versionErr := module.Version(ctx)
	run := outcome.NewRun("vuln-validate npm", version)

	return notedReceipt(ctx, run, versionErr, func(run *sarif.Run) ([]note, error) {
		src, err := directory.Resolved(ctx, ws, npmFiles)
		if err != nil {
			return nil, err
		}

		acc, err := readAccepted(ctx, src)
		if err != nil {
			return nil, err
		}

		judged, err := npmFindings(ctx, treedirectory.Tree{Directory: src})
		if err != nil {
			return nil, err
		}

		if len(judged.examined) == 0 {
			return nil, noneExamined(judged.elsewhere)
		}

		outcome.Reported(run, outcome.KindFile, judged.examined...)
		judgePinned(run, judged.verdict(npmKind, acc,
			"run the tool's overrides generator, as the weekly upgrade does, "+
				"so its lock takes the fix"))

		return slices.Concat(dated(judged.written), judged.unfixed(npmKind, acc),
			passedOver(judged.elsewhere)), unjudged(judged.unasked)
	})
}

// npmFindings returns what is judged of each npm tool's lock in workspace: the
// vulnerabilities of what each locks, by each package its lock installs at its root. A
// lock whose every package is from another registry is not examined, and its packages
// are elsewhere.
func npmFindings(ctx context.Context, workspace tree.Tree) (*judgedLocks, error) {
	locks, err := npmlock.In(ctx, workspace)
	if err != nil {
		return nil, fmt.Errorf("read the locks: %w", err)
	}

	var (
		owners              []lockOwner
		examined, elsewhere []string
		all                 []osv.Package
	)

	locked := map[lockOwner][]osv.Package{}

	for i := range locks {
		lock := &locks[i]

		for _, p := range lock.Elsewhere {
			elsewhere = append(elsewhere, p.Name+" "+p.Version)
		}

		if len(lock.Packages) == 0 && len(lock.Elsewhere) > 0 {
			continue
		}

		examined = append(examined, lock.File)

		// A package that depends on none has a lock too, with nothing in it to judge.
		if len(lock.Packages) == 0 {
			continue
		}

		contents, readErr := workspace.Contents(ctx, lock.File)
		if readErr != nil {
			return nil, fmt.Errorf("read %s: %w", lock.File, readErr)
		}

		roots, rootErr := npmRoots([]byte(contents))
		if rootErr != nil {
			return nil, fmt.Errorf("%s: %w", lock.File, rootErr)
		}

		packages := npmPackages(lock.Packages)

		// Every package the lock locks is attributed to each root package,
		// not to the roots whose dependencies reach it, so a lock of several
		// roots names each in a finding. That is exact enough while no
		// statement accepts an npm vulnerability; one that does should be
		// attributed by the dependency closure of each root.
		for _, owner := range roots {
			owners = append(owners, owner)
			locked[owner] = append(locked[owner], packages...)
		}

		all = append(all, packages...)
	}

	slices.SortFunc(owners, func(a, b lockOwner) int {
		return cmp.Or(strings.Compare(a.name, b.name), strings.Compare(a.version, b.version))
	})
	owners = slices.Compact(owners)

	slices.Sort(elsewhere)
	elsewhere = slices.Compact(elsewhere)

	if len(examined) == 0 {
		return &judgedLocks{elsewhere: elsewhere}, nil
	}

	versions := versionsOf(all)

	answer, err := answerOf(ctx, workspace, npmSource, versions)
	if err != nil {
		return nil, err
	}

	section, err := decoded[marked.Section](answer)
	if err != nil {
		return nil, err
	}

	return &judgedLocks{
		examined:  examined,
		found:     lockFindings(npmKind, owners, locked, standingsIn(section, all)),
		unasked:   answer.Unasked(versions),
		elsewhere: elsewhere,
		written:   writtenOn(answer),
	}, nil
}

// leaveOut says what to do about a check that has nothing to judge in a workspace.
const leaveOut = "leave it out of what this workspace runs, or pin one"

// noneExamined returns why Npm examined no lock: elsewhere are the packages of those there
// are, each locked from another registry.
func noneExamined(elsewhere []string) error {
	if len(elsewhere) == 0 {
		return errors.New("no package is locked, so this would judge nothing: " + leaveOut)
	}

	return fmt.Errorf("nothing could be judged: %s", elsewhereText(elsewhere))
}

// elsewhereID names the note of the packages that are locked from another registry.
const elsewhereID = "locked-elsewhere"

// passedOver returns the note of packages, each with its version, that are locked from
// another registry than npm's own, or none when there are none.
func passedOver(packages []string) []note {
	if len(packages) == 0 {
		return nil
	}

	return []note{{elsewhereID, elsewhereText(packages)}}
}

// elsewhereText says why packages were not judged, and how to have those of a mirror judged.
func elsewhereText(packages []string) string {
	return fmt.Sprintf("%d locked from another registry than npm's own, so no public database was "+
		"asked about them: %s. If that registry mirrors npm's, say so in registryAliases of %s, as "+
		"npm.example.com/mirror: %s",
		len(packages), strings.Join(packages, ", "), policy.File, hosts.Npm)
}

// npmRoots returns the packages that lock, a package-lock.json, installs because the package
// it belongs to or a member of its workspaces asks for them, of whatever kind the dependency
// is, sorted, each at the version it installs. One that npm did not install, as a peer may
// be, is left out.
func npmRoots(lock []byte) ([]lockOwner, error) {
	var file struct {
		Packages map[string]struct {
			Version  string            `json:"version"`
			Runs     map[string]string `json:"dependencies"`
			Develops map[string]string `json:"devDependencies"`
			Optional map[string]string `json:"optionalDependencies"`
			Peers    map[string]string `json:"peerDependencies"`
		} `json:"packages"`
	}
	if err := json.Unmarshal(lock, &file); err != nil {
		return nil, fmt.Errorf("read the lock: %w", err)
	}

	const installed = "node_modules/"

	var roots []lockOwner

	for dir, p := range file.Packages {
		if strings.Contains(dir, installed) {
			continue
		}

		for _, asked := range []map[string]string{p.Runs, p.Develops, p.Optional, p.Peers} {
			for name := range asked {
				// A member has its own copy when the workspaces need several versions.
				version := cmp.Or(
					file.Packages[path.Join(dir, installed, name)].Version,
					file.Packages[installed+name].Version,
				)
				if version != "" {
					roots = append(roots, lockOwner{name, version})
				}
			}
		}
	}

	if len(roots) == 0 {
		return nil, errors.New("installs no package that it or a member of its workspaces asks for")
	}

	slices.SortFunc(roots, func(a, b lockOwner) int {
		return cmp.Or(strings.Compare(a.name, b.name), strings.Compare(a.version, b.version))
	})

	return slices.Compact(roots), nil
}

// npmPackages returns packages as osv.dev names them.
func npmPackages(packages []npmlock.Package) []osv.Package {
	out := make([]osv.Package, len(packages))
	for i, p := range packages {
		out[i] = osv.Package{Ecosystem: osv.Npm, Name: p.Name, Version: p.Version}
	}

	return out
}
