// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"time"

	openvex "github.com/openvex/go-vex/pkg/vex"

	"github.com/khrisrichardson/khres/modules/golang/vuln/pkg/vex"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"

	"dagger/vuln-validate/internal/dagger"
)

// Pruned returns the changes that drop from the OpenVEX documents of source
// what no longer holds: a binary from a statement that accepts a vulnerability
// for it once no pinned binary of its name reaches the vulnerability, or a
// tagged release fixes it, and a crate or npm tool once its locked
// dependencies no longer have the vulnerability, with the statement once it
// names no product. A document it drops from takes its next version, as of
// now, as the OpenVEX specification asks of a changed document. It reads the
// same scans the checks of Binaries, Crates and Npm do, so they agree. It only drops: a
// statement is made by a person, with why. A document it drops nothing from
// is left as it is.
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

	pruned := source
	now := time.Now().UTC().Truncate(time.Second)

	for _, doc := range docs {
		changed, pruneErr := prune(doc.Document, binaries, locked)
		if pruneErr != nil {
			return nil, fmt.Errorf("%s: %w", doc.File, pruneErr)
		}

		if !changed {
			continue
		}

		doc.Version++
		doc.LastUpdated = &now

		contents, encodeErr := vex.Encode(doc.Document)
		if encodeErr != nil {
			return nil, fmt.Errorf("%s: %w", doc.File, encodeErr)
		}

		pruned = pruned.WithNewFile(doc.File, contents)
	}

	return pruned.Changes(source), nil
}

// foundIn returns what workspace's pins have of each kind that a statement can accept:
// what its binaries reach, scanned with database as scanPinned does, and what is judged of
// its locks. A kind that the workspace pins nothing of has nothing found.
func foundIn(
	ctx context.Context, database *dagger.Directory, workspace tree.Tree,
) ([]finding, map[lockKind]judgedLocks, error) {
	_, binaries, err := binaryFindings(ctx, database, workspace)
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

	return binaries, map[lockKind]judgedLocks{crateKind: *crates, npmKind: *npm}, nil
}

// prune drops from doc's not_affected statements each product whose
// vulnerability no longer holds, as binaries and locked find it, and each
// statement left with no product, and reports whether it dropped anything.
// A binary's holds while a finding of binaries matches it and no tagged
// release fixes that finding; a crate's or npm tool's while locked has it,
// or has a package of its kind that was not judged.
func prune(
	doc *openvex.Document, binaries []finding, locked map[lockKind]judgedLocks,
) (bool, error) {
	open := map[string]bool{}
	for _, f := range binaries {
		open[f.binary+" "+f.id] = !f.fixed
	}

	held := map[string]bool{}

	whole := map[lockKind]bool{}

	for kind, judged := range locked {
		whole[kind] = judged.whole()

		for _, f := range judged.found {
			held[string(kind)+" "+f.owner+" "+f.id] = true
		}
	}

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

			holds := open[a.Binary+" "+id]
			if kind, owner := a.lockOwner(); kind != "" {
				// What a statement accepts may be of a package that nothing judged.
				holds = held[string(kind)+" "+owner+" "+id] || !whole[kind]
			}

			if holds {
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
