// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package wolfios

import (
	"fmt"

	apkversion "github.com/knqyf263/go-apk-version"

	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
)

//nolint:gochecknoinits // an owner registers its order in init, as a database/sql driver does
func init() {
	khrespins.RegisterOrder(IsSetter, CompareVersions)
}

// CompareVersions orders two versions of a Wolfi package in apk's version
// order, as cmp.Compare does, so 1.10-r0 is above 1.9-r0 and 2.56.1-r10 above
// 2.56.1-r4. It fails on one that is no apk version.
func CompareVersions(a, b string) (int, error) {
	va, err := apkversion.NewVersion(a)
	if err != nil {
		return 0, fmt.Errorf("version %s: %w", a, err)
	}

	vb, err := apkversion.NewVersion(b)
	if err != nil {
		return 0, fmt.Errorf("version %s: %w", b, err)
	}

	return va.Compare(vb), nil
}

// Floor returns the highest of fixes, versions of a Wolfi package that each
// fix an advisory, above version, the version a module pins, or version itself
// when none is above it, in apk's version order. A pin below a fix is affected
// by that advisory, and the highest such fix clears them all; a fix at or below
// the pin never moves it down.
func Floor(version string, fixes []string) (string, error) {
	floor := version

	for _, fix := range fixes {
		order, err := CompareVersions(fix, floor)
		if err != nil {
			return "", err
		}

		if order > 0 {
			floor = fix
		}
	}

	return floor, nil
}
