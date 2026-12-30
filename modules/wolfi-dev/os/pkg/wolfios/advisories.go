// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package wolfios

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/advisories"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/advisories/marked"
)

// advisoriesName keys Wolfi's section of the advisories file.
const advisoriesName = "wolfi"

// AdvisoryFiles are the files that may pin Wolfi packages: every one with a marked pin.
var AdvisoryFiles = marked.Files

// AdvisoryFloors are what Wolfi's source raises of AdvisoryFiles.
var AdvisoryFloors = marked.Floors

// packages are Wolfi's, as marked pins name them.
var packages = marked.Packages(Pinned)

//nolint:gochecknoinits // an owner registers its source in init, as a database/sql driver does
func init() {
	advisories.Register(&advisories.Source{
		Name:        advisoriesName,
		Files:       marked.Files,
		Find:        packages.Find,
		Outputs:     marked.Floors,
		Marks:       packages.Marks,
		Pinned:      packages.Pinned,
		Fetch:       fetchSection,
		RaiseWithin: raisePins,
	})
}

// fetchSection returns Wolfi's section of the advisories file: the Fixes of pinned, read
// through client.
func fetchSection(
	ctx context.Context, client *http.Client, pinned map[string][]string,
) (json.RawMessage, error) {
	fixes, err := FetchFixes(ctx, client, pinned)
	if err != nil {
		return nil, err
	}

	encoded, err := json.Marshal(fixes)
	if err != nil {
		return nil, fmt.Errorf("encode the fixes: %w", err)
	}

	return encoded, nil
}

// raisePins returns what file holds with each Wolfi pin whose package the section's
// fixes list moved to the highest fix above it that keeps lets it go to, as floor
// decides, and each pin that keeps holds below a higher one.
func raisePins(
	ctx context.Context, section json.RawMessage, file *advisories.File, keeps advisories.Keeps,
) (string, []advisories.Held, error) {
	var f Fixes
	if err := json.Unmarshal(section, &f); err != nil {
		return "", nil, fmt.Errorf("parse Wolfi's advisories: %w", err)
	}

	return raised(ctx, file, &f, keeps)
}

// raised returns what file holds with each Wolfi pin whose package fixes lists moved to the
// highest of those versions above it that keeps lets it go to, and each pin that keeps holds
// below a higher one, or that no version in Wolfi's index lets reach it. A pin at or above
// every fix stays.
func raised(
	ctx context.Context, file *advisories.File, fixes *Fixes, keeps advisories.Keeps,
) (string, []advisories.Held, error) {
	published := func(pin *advisories.Pin, version string) string {
		why := fixes.unpublished(pin.Name, version)
		if why != "" || keeps == nil {
			return why
		}

		return keeps(pin, version)
	}

	return packages.Raise(ctx, file, published, fixes.floor)
}
