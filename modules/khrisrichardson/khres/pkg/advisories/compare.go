// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package advisories

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"time"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// A Difference is what a file that Write wrote says otherwise than a source does now.
type Difference struct {
	// Source is the source's name.
	Source string
	// ID is the vulnerability's, or names what else differs, and Says what differs.
	ID, Says string
	// Since is what may have changed after the file was written, such as the time of the
	// vulnerability's record, so the file may have been right then. It is "" when nothing
	// did: the file never was what the source said.
	Since string
}

// A Comparison is the section of a file and the one that its source gives now.
type Comparison struct {
	Had, Now json.RawMessage
	// Covers reports whether both should have what is known of the package name.
	Covers func(name string) bool
	// Asked reports whether the file says that its source was asked about the package name.
	Asked func(name string) bool
	// Made is a time before which the source had all that the file could have.
	Made time.Time
}

// Compared is what Differences judged.
type Compared struct {
	// Packages are those the sources were asked about, each after its source's name, sorted.
	Packages []string
	// Differences are what the file says otherwise, in the order of the sources.
	Differences []Difference
}

// Differences asks each registered source again, through client, about the packages of
// source, and returns what file, the advisories Write wrote, says otherwise.
//
// The packages are those that source pins and locks, whatever file says it was asked about.
// A source with none of them is not asked. What a source has learned since the day of the
// file is a Difference too, whose Since says so. It fails when file doesn't say when it was
// written, or names a day still to come.
func Differences(
	ctx context.Context, client *http.Client, file []byte, source tree.Tree,
) (*Compared, error) {
	if err := Refused(); err != nil {
		return nil, err
	}

	made, err := madeBy(file)
	if err != nil {
		return nil, err
	}

	out := &Compared{}

	for _, s := range registered() {
		packages, err := s.packages(ctx, source)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", s.Name, err)
		}

		if len(packages) == 0 {
			continue
		}

		found, err := s.differences(ctx, client, file, packages, made)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", s.Name, err)
		}

		for i := range found {
			found[i].Source = s.Name
		}

		out.Differences = append(out.Differences, found...)

		for _, name := range slices.Sorted(maps.Keys(packages)) {
			out.Packages = append(out.Packages, s.Name+" "+name)
		}
	}

	return out, nil
}

// madeBy returns a time by which each source had published all that file has. A source may
// take some hours to serve what it dates, so it is the day before file was written.
func madeBy(file []byte) (time.Time, error) {
	on, err := AskedOn(file)
	if err != nil {
		return time.Time{}, err
	}

	if on == "" {
		return time.Time{}, errors.New("the advisories do not say when they were written")
	}

	day, err := time.Parse(time.DateOnly, on)
	if err != nil {
		return time.Time{}, fmt.Errorf("the day of the advisories: %w", err)
	}

	if day.After(now()) {
		return time.Time{}, fmt.Errorf(
			"the advisories say they were written on %s, a day still to come", on)
	}

	return day.AddDate(0, 0, -1), nil
}

// differences returns what file says of packages otherwise than s does now.
func (s *Source) differences(
	ctx context.Context, client *http.Client, file []byte, packages map[string][]string,
	made time.Time,
) ([]Difference, error) {
	if s.Differs == nil {
		return nil, errors.New("its source cannot compare a file with what it says now, " +
			"which its Differs would")
	}

	had, err := Recorded(file, s.Name)
	if err != nil {
		return nil, err
	}

	if had.Section == nil {
		return []Difference{{ID: "every package", Says: "has no section in the file"}}, nil
	}

	answer, names, err := s.askAbout(ctx, client, packages)
	if err != nil {
		return nil, err
	}

	asked := func(name string) bool {
		_, ok := slices.BinarySearch(had.Asked, name)

		return ok
	}

	found, err := s.Differs(ctx, client, &Comparison{
		Had: had.Section, Now: answer, Asked: asked, Made: made,
		// What a fix brings in now, it may not have then.
		Covers: func(name string) bool {
			_, now := slices.BinarySearch(names, name)
			_, pinned := packages[name]

			return now && (pinned || asked(name))
		},
	})
	if err != nil {
		return nil, fmt.Errorf("compare the advisories: %w", err)
	}

	for _, name := range names {
		if _, pinned := packages[name]; !pinned && !asked(name) {
			found = append(found, Difference{
				ID: name, Says: "was not asked about", Since: "what a pin or its fix brings in",
			})
		}
	}

	return found, nil
}
