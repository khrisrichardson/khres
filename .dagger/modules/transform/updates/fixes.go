// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package updates

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	pinsreport "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/report"
)

// Release is a version of a pin's package.
type Release struct {
	// Purl is the package's, and Symbol the pin's: a Go module's path as go.mod writes it,
	// where the purl is in lower case.
	Purl, Symbol, Version string
}

// TakeFixes has each pin of found take a release that is too young when it fixes a known
// vulnerability: one of the version the pin moves to, or stays at. It takes the oldest
// that fixes all the newest does. A vulnerability the newest still has is one no move
// clears, so it neither starts a move nor stops one.
//
// known returns the vulnerabilities of each release that has any it knows of. When it
// fails, found is left as it is.
func TakeFixes(
	ctx context.Context, found []pinsreport.Found,
	known func(ctx context.Context, of []Release) (map[Release][]string, error),
) error {
	var asked []Release

	for i := range found {
		f := &found[i]
		if len(f.Young) == 0 {
			continue
		}

		for _, version := range append(versionsOf(f.Young), takes(f)) {
			if of := releaseOf(&f.Pin, version); !slices.Contains(asked, of) {
				asked = append(asked, of)
			}
		}
	}

	if len(asked) == 0 {
		return nil
	}

	vulnerable, err := known(ctx, asked)
	if err != nil {
		return fmt.Errorf("known vulnerabilities: %w", err)
	}

	for i := range found {
		takeFix(&found[i], func(version string) []string {
			return vulnerable[releaseOf(&found[i].Pin, version)]
		})
	}

	return nil
}

// takeFix is TakeFixes for one pin. vulnerable returns the vulnerabilities of a version of
// its package.
func takeFix(f *pinsreport.Found, vulnerable func(version string) []string) {
	if len(f.Young) == 0 {
		return
	}

	newest := f.Young[len(f.Young)-1]
	// fixed are the vulnerabilities of version that the newest release does not have.
	fixed := func(version string) []string {
		return slices.DeleteFunc(slices.Clone(vulnerable(version)), func(id string) bool {
			return slices.Contains(vulnerable(newest.Version), id)
		})
	}

	from := takes(f)

	fixes := fixed(from)
	if len(fixes) == 0 {
		return
	}

	at := slices.IndexFunc(f.Young, func(to marker.Pin) bool { return len(fixed(to.Version)) == 0 })

	if to := f.Young[at]; to != f.To {
		f.To, f.Published = to, ""
	}

	f.State, f.Fixes, f.Older = pinsreport.Moves, true, nil
	f.Why = fmt.Sprintf("%s has %s, which %s fixes", from, strings.Join(fixes, ", "), f.To.Version)

	f.Newer = ""
	if f.To != newest {
		f.Newer = newest.Version
	}
}

// takes returns the version the pin of f has once what the lookup found is applied.
func takes(f *pinsreport.Found) string {
	if f.State == pinsreport.Moves {
		return f.To.Version
	}

	return f.Pin.Version
}

func versionsOf(pins []marker.Pin) []string {
	versions := make([]string, len(pins))
	for i := range pins {
		versions[i] = pins[i].Version
	}

	return versions
}

func releaseOf(p *marker.Pin, version string) Release {
	return Release{Purl: p.Purl, Symbol: p.Symbol, Version: version}
}
