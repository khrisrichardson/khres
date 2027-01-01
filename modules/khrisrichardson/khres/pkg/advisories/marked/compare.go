// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package marked

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"reflect"
	"slices"

	"github.com/khrisrichardson/khres/modules/google/osv.dev/pkg/osv"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/advisories"
)

// Differs returns what c's section of a file, which Fetch returned, says otherwise than
// osv.dev, the registry and the published locks do now.
func (o *OSV) Differs(
	ctx context.Context, client *http.Client, c *advisories.Comparison,
) ([]advisories.Difference, error) {
	var had, now Section
	if err := json.Unmarshal(c.Had, &had); err != nil {
		return nil, fmt.Errorf("parse the %s advisories: %w", o.Ecosystem, err)
	}

	if err := json.Unmarshal(c.Now, &now); err != nil {
		return nil, fmt.Errorf("parse the %s advisories of now: %w", o.Ecosystem, err)
	}

	records := &osv.Copy{
		Records: had.Vulnerabilities, Ecosystem: o.Ecosystem, Made: c.Made, Covers: c.Covers,
		Order: o.Order, Release: o.standing,
	}

	found, err := records.Differences(ctx, client, now.Vulnerabilities)
	if err != nil {
		return nil, fmt.Errorf("the %s advisories: %w", o.Ecosystem, err)
	}

	out := make([]advisories.Difference, 0, len(found))
	for _, d := range found {
		out = append(out, advisories.Difference{ID: d.ID, Says: d.Says, Since: d.Since})
	}

	// What a published version locks does not change.
	for _, version := range slices.Sorted(maps.Keys(now.Locked)) {
		switch locked, ok := had.Locked[version]; {
		case !ok:
			out = append(out, advisories.Difference{
				ID: version, Says: "locks packages, and the file lacks them", Since: "the version pinned",
			})
		case !reflect.DeepEqual(locked, now.Locked[version]):
			out = append(out, advisories.Difference{
				ID: version, Says: "locks other packages than the file says",
			})
		}
	}

	return out, nil
}

// standing returns what the registry has of version of the package name.
func (o *OSV) standing(ctx context.Context, name, version string) (osv.Release, error) {
	releases, err := o.Releases(ctx, name)
	if err != nil {
		return osv.Release{}, fmt.Errorf("the releases of %s: %w", name, err)
	}

	for _, r := range releases {
		if r.Version == version {
			return osv.Release{Out: true, Withdrawn: r.Withdrawn, At: r.Published}, nil
		}
	}

	return osv.Release{}, nil
}
