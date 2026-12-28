// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package apply

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
)

// disabled is why Renovate skips a package its own configuration holds, which
// is a decision and not a lookup that failed.
const disabled = "disabled"

// report is what is read of Renovate's report.json: the dependencies of every
// package file, by repository and then by manager, and what went wrong.
type report struct {
	Problems     []problem `json:"problems"`
	Repositories map[string]struct {
		Problems     []problem `json:"problems"`
		PackageFiles map[string][]struct {
			Deps []dependency `json:"deps"`
		} `json:"packageFiles"`
	} `json:"repositories"`
}

// problem is a warning or an error Renovate logged.
type problem struct {
	Message string `json:"msg"`
}

// dependency is a package Renovate looked up, and what it found.
type dependency struct {
	// DepName is the package's purl, without a version.
	DepName string `json:"depName"`
	// DepType is the file whose pins of the package this is about, or empty for
	// those of every file.
	DepType       string `json:"depType"`
	CurrentValue  string `json:"currentValue"`
	CurrentDigest string `json:"currentDigest"`
	// CurrentVersion is the release the lookup found CurrentValue to be. A
	// value that is no version, such as an image's latest, has none.
	CurrentVersion string `json:"currentVersion"`

	SkipReason string   `json:"skipReason"`
	Updates    []update `json:"updates"`
	Warnings   []struct {
		Message string `json:"message"`
	} `json:"warnings"`
}

// update is a version Renovate offers.
type update struct {
	NewValue  string `json:"newValue"`
	NewDigest string `json:"newDigest"`
	// PendingChecks is true of a version the lookup found and holds back, as
	// one released too recently. Renovate offers the newest so when it holds
	// every one.
	PendingChecks bool `json:"pendingChecks"`
	// PendingVersions are newer versions than NewValue, passed over as released too
	// recently.
	PendingVersions []string `json:"pendingVersions"`
	// PrBodyNotes say why, in a report that pkg/pins/report wrote.
	PrBodyNotes []string `json:"prBodyNotes"`
}

// heldBack is a version the report holds back, and why.
type heldBack struct {
	version, why string
}

// tooRecent is why a report holds a version back that does not say why itself: Renovate
// does so for no other reason.
const tooRecent = "the report holds it back as released too recently"

// heldBackIn returns the versions updates hold back, each once.
func heldBackIn(updates []update) []heldBack {
	var out []heldBack

	add := func(version, why string) {
		if !slices.ContainsFunc(out, func(h heldBack) bool { return h.version == version }) {
			out = append(out, heldBack{version: version, why: why})
		}
	}

	for _, u := range updates {
		if u.PendingChecks {
			add(u.NewValue, cmp.Or(strings.Join(u.PrBodyNotes, "; "), tooRecent))
		}

		for _, version := range u.PendingVersions {
			add(version, tooRecent)
		}
	}

	return out
}

// key is what an entry and the pins it is about share. The digest has no
// algorithm, which a report writes for an image and not for a commit.
type key struct {
	purl, version, digest string
}

func (k key) String() string {
	if k.digest == "" {
		return k.purl + " at " + k.version
	}

	return k.purl + " at " + k.version + "@" + k.digest
}

// entry is what a report says of one package at one version.
type entry struct {
	key

	// file is the one whose pins the entry is about, or empty for every file's.
	file string
	// offered is the version the report offers, or nil when it offers none or
	// holds each back.
	offered *update
	// held are the versions the report holds back.
	held []heldBack
	// failed is why Renovate could not look the package up, or empty.
	failed string
}

func (e *entry) String() string {
	if e.file == "" {
		return e.key.String()
	}

	return e.key.String() + " in " + e.file
}

// covers reports whether e is about p.
func (e *entry) covers(p *marker.Pin) bool {
	return e.key == keyOf(p) && (e.file == "" || e.file == p.File)
}

// readReport returns the entries of text, Renovate's report.json, by package
// and version, and what the report says went wrong. It fails on a report that
// cannot be trusted to say what moves: one that does not parse or holds no
// package, one that names no package by its purl, and one that offers a package
// several versions, in one entry or in two. Two entries may be about one package
// at one version when each names a file of its own.
func readReport(text string) (entries []entry, problems []string, err error) {
	var r report
	if err := json.Unmarshal([]byte(text), &r); err != nil {
		return nil, nil, fmt.Errorf("read the report: %w", err)
	}

	var wrong []error

	logged := r.Problems
	seen := map[key][]string{}

	for _, repository := range slices.Sorted(maps.Keys(r.Repositories)) {
		logged = append(logged, r.Repositories[repository].Problems...)
		managers := r.Repositories[repository].PackageFiles

		for _, manager := range slices.Sorted(maps.Keys(managers)) {
			for _, file := range managers[manager] {
				for i := range file.Deps {
					e, err := entryOf(&file.Deps[i])
					if err == nil && overlaps(seen[e.key], e.file) {
						err = fmt.Errorf("the report has two entries for %s", &e)
					}

					if err != nil {
						wrong = append(wrong, err)

						continue
					}

					seen[e.key] = append(seen[e.key], e.file)
					entries = append(entries, e)
				}
			}
		}
	}

	if len(entries)+len(wrong) == 0 {
		return nil, nil, errors.New("the report holds no package")
	}

	for _, p := range logged {
		problems = append(problems, "Renovate logged a problem: "+
			cmp.Or(p.Message, "one with no message"))
	}

	slices.Sort(problems)

	return entries, slices.Compact(problems), errors.Join(wrong...)
}

// overlaps reports whether an entry about file, or every file when it is empty, is
// about a pin that one about a file of seen is about too.
func overlaps(seen []string, file string) bool {
	return slices.Contains(seen, file) || slices.Contains(seen, "") ||
		file == "" && len(seen) > 0
}

// entryOf returns what d says.
func entryOf(d *dependency) (entry, error) {
	offers, held := len(d.Updates), heldBackIn(d.Updates)

	// Those held back go first: a pin that is held does not move on, so what a
	// rebuilt tag names now still matters.
	d.Updates = slices.DeleteFunc(d.Updates, func(u update) bool { return u.PendingChecks })
	holds := len(d.Updates) < offers
	d.Updates = withoutRebuilt(d)

	purl, err := marker.Canonical(d.DepName)
	if err != nil {
		return entry{}, fmt.Errorf("the report names a package by no purl: %w", err)
	}

	e := entry{
		file: d.DepType, purl: purl, version: d.CurrentValue, digest: hexOf(d.CurrentDigest),
		held: held,
	}

	switch {
	case len(d.Updates) > 1:
		offered := make([]string, len(d.Updates))
		for i, u := range d.Updates {
			offered[i] = u.NewValue
		}

		return entry{}, fmt.Errorf("the report offers %s several versions, %s: configure the "+
			"lookup to offer one", &e, strings.Join(offered, ", "))
	case len(d.Updates) == 1:
		e.offered = &update{
			NewValue: d.Updates[0].NewValue, NewDigest: hexOf(d.Updates[0].NewDigest),
		}
	case d.SkipReason != "" && d.SkipReason != disabled:
		e.failed = "Renovate skipped it: " + d.SkipReason
	case len(d.Warnings) > 0:
		messages := make([]string, len(d.Warnings))
		for i, w := range d.Warnings {
			messages[i] = w.Message
		}

		e.failed = "Renovate could not look it up: " + strings.Join(slices.Compact(messages), "; ")
	case d.SkipReason == "" && !holds && d.CurrentVersion == "" && d.CurrentDigest == "":
		// Renovate says nothing more of a source with no version in it. It never
		// does so of a pin with a digest, whose value may be no version.
		e.failed = "Renovate found no version of it, not even the one it is at"
	}

	return e, nil
}

// withoutRebuilt returns d's updates without that of the version it is at, when
// it has another. A publisher that rebuilt a tag and then released a newer one
// has Renovate offer both, and a pin that moves on no longer needs the first.
func withoutRebuilt(d *dependency) []update {
	if len(d.Updates) < 2 {
		return d.Updates
	}

	return slices.DeleteFunc(slices.Clone(d.Updates), func(u update) bool {
		return u.NewValue == d.CurrentValue
	})
}

// hexOf returns digest without its algorithm.
func hexOf(digest string) string {
	if _, hex, ok := strings.Cut(digest, ":"); ok {
		return hex
	}

	return digest
}
