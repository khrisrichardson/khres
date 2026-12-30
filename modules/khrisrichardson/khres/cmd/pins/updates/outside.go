// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package updates

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Masterminds/semver/v3"
	"golang.org/x/mod/module"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
)

// fullVersion matches a version with a major, a minor and a patch, which are all that a
// range of its patches needs, and a pre-release.
var fullVersion = regexp.MustCompile(`^v?(\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?)(?:\+[0-9A-Za-z.-]+)?$`)

// anyVersion is the range of a pin that may move to every version.
const anyVersion = "*"

// Outside returns what says why source's update policy keeps pins of one package from a
// version at now, as pkg/pins/apply asks it. A source with no policy keeps none from any. A pin
// that does not follow the policy has nothing that says so.
//
// It allows the range a rule states, or the patches of the pin's version when none does.
func Outside(
	ctx context.Context, source tree.Tree, now time.Time,
) (func(of []marker.Pin) func(version string) string, error) {
	if ok, err := source.Exists(ctx, File); err != nil || !ok {
		return nil, err
	}

	p, err := policy.Stated(ctx, source)
	if err != nil {
		return nil, err
	}

	p = p.On(now)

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

		return keptBy(p, of)
	}, nil
}

// OutsideRequired returns what Outside does for the direct requirements of source's go.mod
// files, which all follow its update policy.
func OutsideRequired(
	ctx context.Context, source tree.Tree, now time.Time,
) (func(of []marker.Pin) func(version string) string, error) {
	if ok, err := source.Exists(ctx, File); err != nil || !ok {
		return nil, err
	}

	p, err := policy.Stated(ctx, source)
	if err != nil {
		return nil, err
	}

	p = p.On(now)

	return func(of []marker.Pin) func(version string) string { return keptBy(p, of) }, nil
}

// Within returns those of versions that p allows pin, in their order.
func Within(p *policy.Policy, pin *marker.Pin, versions []string) []string {
	why := keptBy(p, []marker.Pin{*pin})

	return slices.DeleteFunc(slices.Clone(versions), func(v string) bool { return why(v) != "" })
}

// keptBy returns what says why p keeps any of pins from a version, or nothing.
func keptBy(p *policy.Policy, pins []marker.Pin) func(version string) string {
	return func(version string) string {
		for i := range pins {
			u := p.For(&pins[i])
			if why := keeps(&u, &pins[i], version); why != "" {
				return why
			}
		}

		return ""
	}
}

// keeps returns why u, what the policy says of pin, keeps it from version, or nothing.
func keeps(u *policy.Update, pin *marker.Pin, version string) string {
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
		return unstable(u, pin, version)
	}

	within, rangeErr := semver.NewConstraint(allowed)
	if err != nil || rangeErr != nil || isAPK || !within.Check(v) {
		return says
	}

	return ""
}

// unstable returns why u keeps pin, a release, from version, a pre-release, or nothing.
func unstable(u *policy.Update, pin *marker.Pin, version string) string {
	// An APK's revision reads as a pre-release, as does a commit that Go writes between two
	// releases, and neither is one.
	if strings.HasPrefix(pin.Purl, "pkg:apk/") || module.IsPseudoVersion(version) ||
		!preRelease(version) || u.PreReleases || preRelease(pin.Version) {
		return ""
	}

	return "it is a pre-release, and no rule of " + File + " says ignoreUnstable: false"
}

// preRelease reports whether version is a pre-release.
func preRelease(version string) bool {
	v, err := semver.NewVersion(version)

	return err == nil && v.Prerelease() != ""
}
