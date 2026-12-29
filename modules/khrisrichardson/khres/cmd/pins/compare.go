// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"time"

	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
	pinsreport "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/report"

	"dagger/pins/internal/dagger"
	"dagger/pins/lookups"
)

// CompareLookups returns, in Markdown, each marked pin of the workspace that Apply would
// treat differently by another lookup's report than by Lookup's, with what each comes to
// and why, and changes nothing.
//
// Apply judges what either lookup offers, so the versions compared are the ones it would
// write. A pin that only one lookup knows a newer version of, or that one could not look
// up, is listed too, though both leave it where it is. Lookup runs after the other did, so a
// release published in between is a difference that is neither's.
//
// The rules of update-policy.yaml whose day has passed follow, since they are there to
// remove.
// +cache="session"
func (p *Pins) CompareLookups(
	ctx context.Context,
	ws *dagger.Workspace,
	// The other lookup's report, Renovate's report.json with each package named by its
	// purl, as Lookup writes it.
	report *dagger.File,
	// What the comparison calls the other lookup.
	// +optional
	// +default="The report"
	from string,
) (string, error) {
	source := treedirectory.Tree{Directory: lookupFiles.Source(ws)}

	text, err := report.Contents(ctx)
	if err != nil {
		return "", fmt.Errorf("read the report: %w", err)
	}

	marked, err := khrespins.Marked(ctx, source)
	if err != nil {
		return "", err
	}

	found := &lookups.LookedUp{}
	if found.Found, found.Problems, err = pinsreport.Read(text, marked); err != nil {
		return "", err
	}

	other, err := p.follow(ctx, from, source, found)
	if err != nil {
		return "", err
	}

	now := time.Now()
	if found, err = p.askRenovate(ctx, source, now); err != nil {
		return "", err
	}

	asked, err := p.follow(ctx, "Renovate", source, found)
	if err != nil {
		return "", err
	}

	rules, err := policy.Stated(ctx, source)
	if err != nil {
		return "", err
	}

	return lookups.Compare(other, asked, rules.Passed(now)), nil
}

// follow returns what applying found, which the lookup called name found of source, does.
func (p *Pins) follow(
	ctx context.Context, name string, source treedirectory.Tree, found *lookups.LookedUp,
) (*lookups.Followed, error) {
	report, err := pinsreport.Write(found.Found, found.Problems)
	if err != nil {
		return nil, err
	}

	applied, err := p.applyReport(ctx, source.Directory, report)
	if err != nil {
		return nil, fmt.Errorf("apply what %s found: %w", name, err)
	}

	moved := source.Directory
	for _, file := range slices.Sorted(maps.Keys(applied.Written)) {
		moved = moved.WithNewFile(file, applied.Written[file])
	}

	after, err := khrespins.Marked(ctx, treedirectory.Tree{Directory: moved})
	if err != nil {
		return nil, err
	}

	return &lookups.Followed{Name: name, Found: found, Applied: applied, After: after}, nil
}
