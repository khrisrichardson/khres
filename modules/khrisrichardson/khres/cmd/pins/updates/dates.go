// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package updates

import (
	"context"
	"fmt"
	"time"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	pinsreport "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/report"
)

// Dates say when what a lookup found was published, where the lookup's own source does not.
type Dates struct {
	// Branch returns the newest commit that was committed by cutoff among those of the Git
	// repository at url from offered back to pinned, which is not one of them, and when it
	// was. When none was, it returns no commit, and when offered was committed.
	Branch func(ctx context.Context, url, offered, pinned string, cutoff time.Time) (
		commit string, at time.Time, err error)
	// Tag returns when the commit that tag names in the Git repository at url was committed.
	Tag func(ctx context.Context, url, tag string) (time.Time, error)
	// Archive returns when the archive at address was published at version, or the zero time
	// when nothing knows how its host dates one.
	Archive func(ctx context.Context, address, version string) (time.Time, error)
}

// TakeDates has each pin of found that waits only for want of a date take what it waits
// for, once dates says that it was published by the pin's cutoff. One published later goes
// on waiting, with its date. A branch's pin takes the newest commit old enough, since a
// lookup finds only the branch's head. One whose date could not be read could not be
// looked up, and says why.
func TakeDates(
	ctx context.Context, found []pinsreport.Found, cutoff func(pin *marker.Pin) time.Time,
	dates Dates,
) {
	for i := range found {
		if !found[i].Undated {
			continue
		}

		if err := takeDate(ctx, &found[i], cutoff(&found[i].Pin), dates); err != nil {
			found[i] = pinsreport.Found{
				Pin: found[i].Pin, Why: "when what is newer was published is unknown: " + err.Error(),
			}
		}
	}
}

// datedBy returns what f waits for and when dates says that it was published, or the zero
// time when nothing says so. Of a branch it returns the newest commit old enough by cutoff.
func datedBy(
	ctx context.Context, f *pinsreport.Found, cutoff time.Time, dates Dates,
) (to marker.Pin, at time.Time, err error) {
	to = f.To
	archive, isArchive := f.Pin.Archive()
	repository, inGit := f.Pin.GitRepository()

	switch {
	case isArchive:
		at, err = dates.Archive(ctx, archive, to.Version)
	case inGit && to.Version != f.Pin.Version:
		at, err = dates.Tag(ctx, repository, to.Version)
	case inGit:
		var commit string

		commit, at, err = dates.Branch(ctx, repository, to.Digest, f.Pin.Digest, cutoff)
		if commit != "" {
			to.Digest = commit
		}
	}

	return to, at, err
}

// takeDate is TakeDates of one pin.
func takeDate(
	ctx context.Context, f *pinsreport.Found, cutoff time.Time, dates Dates,
) error {
	to, at, err := datedBy(ctx, f, cutoff, dates)

	switch {
	case err != nil:
		return err
	case at.Unix() <= 0:
		return nil
	}

	f.Undated, f.Published = false, at.UTC().Format(time.RFC3339)

	if at.After(cutoff) {
		f.Why = fmt.Sprintf("it was published %s, and the release-age floor wants %s or earlier",
			f.Published, cutoff.UTC().Format(time.RFC3339))

		return nil
	}

	if to != f.To {
		f.Newer = f.To.Digest
	}

	f.State, f.To, f.Why, f.Young = pinsreport.Moves, to, "", nil

	return nil
}
