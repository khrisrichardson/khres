// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package updates

import (
	"context"
	"fmt"
	"strings"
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

// takeDate is TakeDates of one pin.
func takeDate(
	ctx context.Context, f *pinsreport.Found, cutoff time.Time, dates Dates,
) error {
	const github = "pkg:github/"

	var (
		at  time.Time
		err error
	)

	to := f.To

	if address, ok := f.Pin.Archive(); ok {
		at, err = dates.Archive(ctx, address, to.Version)
	} else if repository, onGitHub := strings.CutPrefix(f.Pin.Purl, github); onGitHub {
		var commit string

		repository, _, _ = strings.Cut(repository, "#")

		commit, at, err = dates.Branch(
			ctx, "https://github.com/"+repository, to.Digest, f.Pin.Digest, cutoff)
		if commit != "" {
			to.Digest = commit
		}
	}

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
