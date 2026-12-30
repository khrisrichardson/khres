// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package updates

import (
	"context"
	"fmt"
	"strings"

	"github.com/Masterminds/semver/v3"
	"golang.org/x/mod/module"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
)

// Kept returns what says why a rule of source's update policy keeps pin from a version,
// or nothing when no rule states a range that leaves it out, has the pin wait for
// approval, or leaves it to something else. With no rule, and with no policy, it keeps a
// release from a pre-release alone.
//
// A rule that holds until a day keeps it past that day too: what asks here is read from the
// workspace alone, and would change with no change to it.
//
// It is for a fix, which a pin takes unless a rule says otherwise. Outside is for any
// release, which a pin takes only when a rule says so.
func Kept(
	ctx context.Context, source tree.Tree,
) (func(pin *marker.Pin, version string) (why string), error) {
	ok, err := source.Exists(ctx, File)
	if err != nil {
		return nil, err
	}

	if !ok {
		return func(pin *marker.Pin, version string) string {
			return states(&policy.Update{}, pin, version)
		}, nil
	}

	p, err := policy.Stated(ctx, source)
	if err != nil {
		return nil, err
	}

	return func(pin *marker.Pin, version string) string {
		u := p.For(pin)

		return states(&u, pin, version)
	}, nil
}

// states returns why u, what the policy says of pin, states that it may not move to
// version, or nothing.
func states(u *policy.Update, pin *marker.Pin, version string) string {
	if u.Disabled != "" {
		return leftBy(u.Disabled)
	}

	if u.Approval != "" {
		return fmt.Sprintf("%s leaves it for someone to approve: %s", File, u.Approval)
	}

	if u.AllowedVersions == "" || u.AllowedVersions == anyVersion {
		return unstable(u, pin, version)
	}

	if strings.HasPrefix(pin.Purl, "pkg:apk/") {
		return fmt.Sprintf("%s allows %s, a range that cannot be read for an APK: %s",
			File, u.AllowedVersions, u.Description)
	}

	// Go writes a commit between two releases as a pre-release of the later, and it is
	// none, so a range has it when it has the release before.
	if module.IsPseudoVersion(version) {
		base, err := module.PseudoVersionBase(version)
		if err != nil || base == "" {
			base = "v0.0.0"
		}

		version = base
	}

	within, rangeErr := semver.NewConstraint(u.AllowedVersions)

	v, err := semver.NewVersion(version)
	if err != nil || rangeErr != nil || !within.Check(v) {
		return fmt.Sprintf("%s allows %s: %s", File, u.AllowedVersions, u.Description)
	}

	return ""
}
