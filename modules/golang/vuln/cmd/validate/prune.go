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

	openvex "github.com/openvex/go-vex/pkg/vex"

	"github.com/khrisrichardson/khres/modules/golang/vuln/pkg/vex"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"

	"dagger/vuln-validate/internal/dagger"
)

// Pruned returns the changes that drop from the OpenVEX documents of source that name
// vuln-transform/accepted as their tooling what no longer holds: a binary from a statement
// that accepts a vulnerability for it once no pinned binary of its name reaches the
// vulnerability, or a tagged release fixes it, and a crate or npm tool once its locked
// dependencies no longer have the vulnerability, with the statement once it names no
// product. A document it drops from takes its next version, as of now, as the OpenVEX
// specification asks of a changed document. It reads the same scans the checks of
// Binaries, Crates and Npm do, so they agree. It only drops: a statement is made by a
// person, with why. A document it drops nothing from is left as it is, and so is one that
// names no such tooling, such as one that is published with a release. It fails rather
// than drop a field that the OpenVEX library doesn't know.
//
// Those checks can't run on a workspace that pins nothing of their kind. Here such a kind
// has no vulnerability, so its statements go, while a crate or a lock that is there and
// was not judged keeps its kind's.
//
// It runs once a session, since the vulnerability databases change with no
// change here.
// +cache="session"
func (v *VulnValidate) Pruned(
	ctx context.Context, source *dagger.Directory,
) (*dagger.Changeset, error) {
	docs, err := vex.Read(ctx, treedirectory.Tree{Directory: source})
	if err != nil {
		return nil, err
	}

	binaries, locked, err := foundIn(ctx, v.Database, treedirectory.Tree{Directory: source})
	if err != nil {
		return nil, err
	}

	contents, err := prunedDocuments(docs, binaries, locked, time.Now().UTC().Truncate(time.Second))
	if err != nil {
		return nil, err
	}

	pruned := source
	for _, file := range slices.Sorted(maps.Keys(contents)) {
		pruned = pruned.WithNewFile(file, contents[file])
	}

	return pruned.Changes(source), nil
}

// prunedDocuments returns what each of docs that Pruned changes, as of now, then holds, by its
// file, given what binaries and locked find.
func prunedDocuments(
	docs []vex.Document, binaries []finding, locked map[lockKind]judgedLocks, now time.Time,
) (map[string]string, error) {
	pruned := map[string]string{}

	for i := range docs {
		doc := &docs[i]
		if !doc.Kept() {
			continue
		}

		unread, err := doc.Unread()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", doc.File, err)
		}

		changed, pruneErr := prune(doc.Document, binaries, locked)
		if pruneErr != nil {
			return nil, fmt.Errorf("%s: %w", doc.File, pruneErr)
		}

		if !changed {
			continue
		}

		if len(unread) > 0 {
			return nil, fmt.Errorf("%s: a statement no longer holds, and writing the document "+
				"without it would drop what OpenVEX doesn't define: %s; drop the statement by hand",
				doc.File, strings.Join(unread, ", "))
		}

		doc.Version++
		doc.LastUpdated = &now

		contents, encodeErr := vex.Encode(doc.Document)
		if encodeErr != nil {
			return nil, fmt.Errorf("%s: %w", doc.File, encodeErr)
		}

		pruned[doc.File] = contents
	}

	return pruned, nil
}

// foundIn returns what workspace's pins have of each kind that a statement can accept:
// what its binaries reach, scanned with database as scanPinned does, and what is judged of
// its locks. A kind that the workspace pins nothing of has nothing found.
func foundIn(
	ctx context.Context, database *dagger.Directory, workspace tree.Tree,
) ([]finding, map[lockKind]judgedLocks, error) {
	binaries, err := binaryFindings(ctx, database, workspace)
	if err != nil {
		return nil, nil, err
	}

	_, crates, err := pinnedCrateFindings(ctx, workspace)
	if err != nil {
		return nil, nil, err
	}

	npm, err := npmFindings(ctx, workspace)
	if err != nil {
		return nil, nil, err
	}

	return binaries.found, map[lockKind]judgedLocks{crateKind: *crates, npmKind: *npm}, nil
}

// prune drops from doc's not_affected statements each product whose
// vulnerability no longer holds, as binaries and locked find it, and each
// statement left with no product, and reports whether it dropped anything.
// A binary's holds while a finding of binaries matches it and no tagged
// release fixes that finding; a crate's or npm tool's while locked has it,
// or has a package of its kind that was not judged. One that names a version holds only while
// that version is pinned.
func prune(
	doc *openvex.Document, binaries []finding, locked map[lockKind]judgedLocks,
) (bool, error) {
	changed := false
	kept := doc.Statements[:0]

	for i := range doc.Statements {
		s := doc.Statements[i]
		if s.Status != openvex.StatusNotAffected {
			kept = append(kept, s)

			continue
		}

		id := string(s.Vulnerability.Name)
		products := s.Products[:0]

		for _, p := range s.Products {
			a, err := productEntry(p.ID)
			if err != nil {
				return false, fmt.Errorf("statement of %s: %w", id, err)
			}

			a.ID, a.IDs = id, []string{id}

			if holds(&a, binaries, locked) {
				products = append(products, p)
			}
		}

		changed = changed || len(products) < len(s.Products)

		if s.Products = products; len(products) > 0 {
			kept = append(kept, s)
		}
	}

	doc.Statements = kept

	return changed, nil
}

// holds reports whether binaries or locked still have what a accepts, as prune says.
func holds(a *accepted, binaries []finding, locked map[lockKind]judgedLocks) bool {
	kind, _ := a.lockOwner()
	if kind == "" {
		return slices.ContainsFunc(binaries, func(f finding) bool {
			return !f.fixed && f.acceptedBy(a)
		})
	}

	judged, ok := locked[kind]

	// What a statement accepts may be of a package that nothing judged.
	return !ok || !judged.whole() ||
		slices.ContainsFunc(judged.found, func(f lockFinding) bool { return f.acceptedBy(a) })
}
