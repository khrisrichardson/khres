// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package apply

import (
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
// package file, by repository and then by manager.
type report struct {
	Repositories map[string]struct {
		PackageFiles map[string][]struct {
			Deps []dependency `json:"deps"`
		} `json:"packageFiles"`
	} `json:"repositories"`
}

// dependency is a package Renovate looked up, and what it found.
type dependency struct {
	// DepName is the package's purl, without a version.
	DepName       string   `json:"depName"`
	CurrentValue  string   `json:"currentValue"`
	CurrentDigest string   `json:"currentDigest"`
	SkipReason    string   `json:"skipReason"`
	Updates       []update `json:"updates"`
	Warnings      []struct {
		Message string `json:"message"`
	} `json:"warnings"`
}

// update is a version Renovate offers.
type update struct {
	NewValue  string `json:"newValue"`
	NewDigest string `json:"newDigest"`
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

	// offered is the version the report offers, or nil when it offers none.
	offered *update
	// failed is why Renovate could not look the package up, or empty.
	failed string
}

// readReport returns the entries of text, Renovate's report.json, by package
// and version. It fails on a report that cannot be trusted to say what moves:
// one that does not parse or holds no package, one that names no package by its
// purl, and one that offers a package several versions, in one entry or in two.
func readReport(text string) ([]entry, error) {
	var r report
	if err := json.Unmarshal([]byte(text), &r); err != nil {
		return nil, fmt.Errorf("read the report: %w", err)
	}

	var (
		entries []entry
		wrong   []error
	)

	seen := map[key]bool{}

	for _, repository := range slices.Sorted(maps.Keys(r.Repositories)) {
		managers := r.Repositories[repository].PackageFiles

		for _, manager := range slices.Sorted(maps.Keys(managers)) {
			for _, file := range managers[manager] {
				for i := range file.Deps {
					e, err := entryOf(&file.Deps[i])
					if err == nil && seen[e.key] {
						err = fmt.Errorf("the report has two entries for %s", e.key)
					}

					if err != nil {
						wrong = append(wrong, err)

						continue
					}

					seen[e.key] = true
					entries = append(entries, e)
				}
			}
		}
	}

	if len(entries)+len(wrong) == 0 {
		return nil, errors.New("the report holds no package")
	}

	return entries, errors.Join(wrong...)
}

// entryOf returns what d says.
func entryOf(d *dependency) (entry, error) {
	d.Updates = withoutRebuilt(d)

	purl, err := marker.Canonical(d.DepName)
	if err != nil {
		return entry{}, fmt.Errorf("the report names a package by no purl: %w", err)
	}

	e := entry{purl: purl, version: d.CurrentValue, digest: hexOf(d.CurrentDigest)}

	switch {
	case len(d.Updates) > 1:
		offered := make([]string, len(d.Updates))
		for i, u := range d.Updates {
			offered[i] = u.NewValue
		}

		return entry{}, fmt.Errorf("the report offers %s several versions, %s: configure the "+
			"lookup to offer one", e.key, strings.Join(offered, ", "))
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
