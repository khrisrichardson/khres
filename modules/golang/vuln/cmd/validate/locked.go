// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	packageurl "github.com/package-url/packageurl-go"

	"github.com/khrisrichardson/khres/modules/google/osv.dev/pkg/osv"
)

// A lockKind is a kind of pin that locks its dependencies, whose locked
// versions Crates and Npm judge.
type lockKind string

const (
	// crateKind is a pinned crate, which locks what its published Cargo.lock
	// locks.
	crateKind lockKind = "crate"
	// npmKind is an npm tool, which locks what its package-lock.json locks.
	npmKind lockKind = "npm"
)

// lockFinding is a vulnerability that the dependencies a pin locks have, and
// the dependency that has it: owner is the crate, or a package an npm tool's
// package-lock.json installs at its root, and version is the owner's.
type lockFinding struct {
	kind       lockKind
	owner      string
	version    string
	id         string
	dependency string
}

// acceptedBy reports whether a accepts what f found, at the version of its owner.
func (f *lockFinding) acceptedBy(a *accepted) bool {
	kind, owner := a.lockOwner()

	return kind == f.kind && owner == f.owner && slices.Contains(a.IDs, f.id) && a.at(f.version)
}

// lockOwner is what locks its dependencies: a crate, or a package that an npm tool's lock
// installs at its root.
type lockOwner struct{ name, version string }

// judgedLocks is what is judged of the locks of one kind of pin.
type judgedLocks struct {
	// examined are the files or the packages whose locks were judged.
	examined []string
	// found are the vulnerabilities that a later version fixes in what they lock.
	found []lockFinding
	// unasked are what the workspace's advisories were not asked about, of which nothing
	// is judged.
	unasked []string
	// elsewhere are the packages that no public database is to be asked about, so nothing
	// is judged of them either: those locked from a registry of the workspace's own.
	elsewhere []string
	// written says when those advisories were written, or is "" without them.
	written string
}

// verdict returns what lockVerdict does of what was found. While a package was not judged, a
// statement that accepts what nothing has may be of that one, so none is said to outlive its
// finding. Nor is one of a document that isn't kept.
func (j *judgedLocks) verdict(kind lockKind, acc []accepted, remedy string) []result {
	found := lockVerdict(kind, j.found, acc, remedy)

	return slices.DeleteFunc(found, func(r result) bool {
		return !j.whole() && r.rule == ruleAcceptanceOutlives
	})
}

// whole reports whether every package was judged.
func (j *judgedLocks) whole() bool { return len(j.unasked) == 0 && len(j.elsewhere) == 0 }

// product returns the package URL an accepting statement names owner, a pin
// of kind, by.
func (kind lockKind) product(owner string) string {
	t := cargoType
	if kind == npmKind {
		t = npmType
	}

	namespace, name, scoped := strings.CutLast(owner, "/")
	if !scoped {
		namespace, name = "", owner
	}

	return packageurl.NewPackageURL(t, namespace, name, "", nil, "").ToString()
}

// lockOwner returns the kind and owner of a's entry when it accepts locked
// dependencies' vulnerabilities, and an empty kind otherwise.
func (a *accepted) lockOwner() (kind lockKind, owner string) {
	switch {
	case a.Crate != "":
		return crateKind, a.Crate
	case a.Npm != "":
		return npmKind, a.Npm
	}

	return "", ""
}

// lockFindings returns, for each owner of kind, in order, the vulnerabilities
// of the packages it locks that a version above the locked one fixes, as fixed,
// osv.FixedAt's answer, gives them.
func lockFindings(
	kind lockKind, owners []lockOwner, locked map[lockOwner][]osv.Package,
	fixed map[osv.Package]map[string][]string,
) []lockFinding {
	out := make([]lockFinding, 0, len(owners))
	for _, owner := range owners {
		byID := map[string]string{}

		for _, p := range locked[owner] {
			for id, versions := range fixed[p] {
				if slices.ContainsFunc(versions, func(v string) bool { return semverAbove(v, p.Version) }) {
					byID[id] = p.Name + " " + p.Version
				}
			}
		}

		for _, id := range slices.Sorted(maps.Keys(byID)) {
			out = append(out, lockFinding{
				kind: kind, owner: owner.name, version: owner.version, id: id, dependency: byID[id],
			})
		}
	}

	return out
}

// lockVerdict returns a result for each owner of kind with findings its
// accepted entry does not list, at its package URL, and, of the entries of kind
// that are kept, for each ID one lists that no finding has and for each with no reason.
// remedy says how an owner's findings clear, besides accepting them.
func lockVerdict(kind lockKind, found []lockFinding, acc []accepted, remedy string) []result {
	var (
		entries []accepted
		out     []result
	)

	for i := range acc {
		k, _ := acc[i].lockOwner()
		if k != kind {
			continue
		}

		if acc[i].Kept && strings.TrimSpace(acc[i].Reason) == "" {
			out = append(out, result{
				acc[i].File, ruleAcceptanceUnreasoned,
				fmt.Sprintf("%s %s has no reason", kind, acc[i].titled()),
			})
		}

		entries = append(entries, acc[i])
	}

	byOwner, versions := map[string][]string{}, map[string][]string{}

	for _, f := range found {
		if f.kind != kind ||
			slices.ContainsFunc(entries, func(a accepted) bool { return f.acceptedBy(&a) }) {
			continue
		}

		// Two versions of an owner may lock the same dependency.
		if said := f.id + " in " + f.dependency; !slices.Contains(byOwner[f.owner], said) {
			byOwner[f.owner] = append(byOwner[f.owner], said)
		}

		versions[f.owner] = append(versions[f.owner], f.version)
	}

	for _, o := range slices.Sorted(maps.Keys(byOwner)) {
		out = append(out, result{kind.product(o), ruleLockFixed, fmt.Sprintf(
			"%s %s locks dependencies with vulnerabilities later versions fix (%s): %s, "+
				"or accept each with an OpenVEX statement that %s is not_affected, and why",
			kind, o, strings.Join(byOwner[o], ", "), remedy, acceptable(kind.product(o), versions[o]...))})
	}

	// Any statement accepts, and only those of the list that is kept have to hold.
	entries = answerable(entries)

	slices.SortStableFunc(entries, func(a, b accepted) int {
		return strings.Compare(a.name(), b.name())
	})

	for i := range entries {
		a := entries[i]

		for _, id := range a.IDs {
			one := a
			one.IDs = []string{id}

			if !slices.ContainsFunc(found, func(f lockFinding) bool { return f.acceptedBy(&one) }) {
				out = append(out, result{
					a.File, ruleAcceptanceOutlives,
					fmt.Sprintf("%s %s no longer locks a dependency with %s; drop it", kind, a.titled(), id),
				})
			}
		}
	}

	return out
}
