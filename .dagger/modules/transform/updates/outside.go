// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package updates

import (
	"context"
	"fmt"
	"strings"

	"github.com/Masterminds/semver/v3"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
)

// anyVersion is the range of a pin that may move to every version.
const anyVersion = "*"

// Outside returns what says why source's update policy keeps pins of one package from a
// version, as pkg/pins/apply asks it. A source with no policy keeps none from any. A pin
// that does not follow the policy has nothing that says so.
//
// It allows what Of has the transformers pick from: the range a rule states, or the
// patches of the pin's version when none does.
func Outside(
	ctx context.Context, source tree.Tree,
) (func(of []marker.Pin) func(version string) string, error) {
	if ok, err := source.Exists(ctx, File); err != nil || !ok {
		return nil, err
	}

	p, err := stated(ctx, source)
	if err != nil {
		return nil, err
	}

	following, err := followersOf(ctx, source)
	if err != nil {
		return nil, err
	}

	return func(of []marker.Pin) func(version string) string {
		for i := range of {
			if _, ok := following[placeOf(&of[i])]; !ok {
				return nil
			}
		}

		return func(version string) string {
			for i := range of {
				if why := keeps(p.For(&of[i]), &of[i], version); why != "" {
					return why
				}
			}

			return ""
		}
	}, nil
}

// keeps returns why u, what the policy says of pin, keeps it from version, or nothing.
func keeps(u policy.Update, pin *marker.Pin, version string) string {
	isAPK := strings.HasPrefix(pin.Purl, "pkg:apk/")
	allowed, says := u.AllowedVersions, fmt.Sprintf("%s allows %s: %s", File, u.AllowedVersions,
		u.Description)

	if allowed == "" {
		at := fullVersion.FindStringSubmatch(pin.Version)
		if at == nil || isAPK {
			return "no rule of " + File + " says what it may move to"
		}

		allowed = "~" + at[1]
		says = "no rule of " + File + " says what it may move to, so it takes patches alone, " + allowed
	}

	v, err := semver.NewVersion(version)

	if allowed == anyVersion {
		// An APK's revision reads as a pre-release, and is none.
		if err != nil || isAPK || v.Prerelease() == "" || u.PreReleases || preRelease(pin.Version) {
			return ""
		}

		return "it is a pre-release, and no rule of " + File + " says ignoreUnstable: false"
	}

	within, rangeErr := semver.NewConstraint(allowed)
	if err != nil || rangeErr != nil || isAPK || !within.Check(v) {
		return says
	}

	return ""
}

// preRelease reports whether version is a pre-release.
func preRelease(version string) bool {
	v, err := semver.NewVersion(version)

	return err == nil && v.Prerelease() != ""
}
