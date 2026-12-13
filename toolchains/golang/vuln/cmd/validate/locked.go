// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/toolchains/google/osv.dev/pkg/osv"
)

// A lockKind is a kind of pin that locks its dependencies, whose locked
// versions Crates and Npm ask osv.dev about.
type lockKind string

const (
	// crateKind is a pinned crate, which locks what its published Cargo.lock
	// locks.
	crateKind lockKind = "crate"
	// npmKind is an npm tool, which locks what its package-lock.json locks.
	npmKind lockKind = "npm"
)

// lockFinding is a vulnerability that the dependencies a pin locks have, and
// the dependency that has it: owner is the crate, or the directory of the npm
// tool's package-lock.json.
type lockFinding struct {
	kind       lockKind
	owner      string
	id         string
	dependency string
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
	kind lockKind, owners []string, locked map[string][]osv.Package,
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
			out = append(out, lockFinding{kind: kind, owner: owner, id: id, dependency: byID[id]})
		}
	}

	return out
}

// lockVerdict fails on each finding of kind that its owner's accepted entry
// does not list, on each ID an entry of kind lists that no finding has, and on
// an entry of kind with no reason. remedy says how an owner's findings clear,
// besides accepting them.
func lockVerdict(kind lockKind, found []lockFinding, acc []accepted, remedy string) error {
	entries := map[string]accepted{}

	var errs []error

	for _, a := range acc {
		k, owner := a.lockOwner()
		if k != kind {
			continue
		}

		if strings.TrimSpace(a.Reason) == "" {
			errs = append(errs, fmt.Errorf("%s: %s %s has no reason", acceptedFile, kind, owner))
		}

		entries[owner] = a
	}

	seen := map[string]bool{}
	byOwner := map[string][]string{}

	for _, f := range found {
		if f.kind != kind {
			continue
		}

		seen[f.owner+" "+f.id] = true
		if !slices.Contains(entries[f.owner].IDs, f.id) {
			byOwner[f.owner] = append(byOwner[f.owner], f.id+" in "+f.dependency)
		}
	}

	for _, o := range slices.Sorted(maps.Keys(byOwner)) {
		errs = append(errs, fmt.Errorf(
			"%s %s locks dependencies with vulnerabilities later versions fix (%s): %s, "+
				"or accept their IDs for %s in %s with a reason",
			kind, o, strings.Join(byOwner[o], ", "), remedy, o, acceptedFile))
	}

	for _, o := range slices.Sorted(maps.Keys(entries)) {
		for _, id := range entries[o].IDs {
			if !seen[o+" "+id] {
				errs = append(errs, fmt.Errorf("%s: %s %s no longer locks a dependency with %s; drop it",
					acceptedFile, kind, o, id))
			}
		}
	}

	return errors.Join(errs...)
}
