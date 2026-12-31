// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"

	"chainguard.dev/apko/pkg/apk/apk"
)

// Versions returns the versions of these packages that Wolfi has now.
//
// Each is a name=version, as apk add takes it, in the order of the names. A
// package Wolfi does not have gives none.
//
// It reads Wolfi's index for each architecture the lock covers, from the repositories
// the pinned image's apk reads, and fails when one of the image's keys does not verify
// an index's signature. A version counts only when the index of every architecture has
// it, as a pin is installed on each. One Wolfi withdrew is in no index. With another
// repository, it reads that one's indexes and asks Wolfi nothing, and the same keys
// verify them, so it has to be a mirror of Wolfi's. It says that a version is published,
// and checks no package's content, which the lock's checksums do.
// +cache="session"
func (*Wolfi) Versions(
	ctx context.Context,
	// The packages' names, such as cosign-3.
	names []string,
	// The address of the repository to read in place of the image's, such as
	// https://apk.example.com/os.
	// +optional
	repository string,
) ([]string, error) {
	indexes := make([][]apk.NamedIndex, 0, len(lockPlatforms))

	for _, platform := range lockPlatforms {
		_, repositories, keys, err := baseConfig(ctx, wolfiBasePin, platform)
		if err != nil {
			return nil, err
		}

		if repository != "" {
			repositories = []string{strings.TrimSuffix(repository, "/")}
		}

		read, err := readIndexes(ctx, repositories, keys, apkArchitecture(platform))
		if err != nil {
			return nil, err
		}

		indexes = append(indexes, read)
	}

	return versionsIn(names, indexes)
}

// versionsIn returns, as name=version, the versions of each of names that the
// indexes of every architecture have, given those of each. It fails when an architecture has none
// to read, which would pass for a Wolfi with no packages.
func versionsIn(names []string, byArchitecture [][]apk.NamedIndex) ([]string, error) {
	has := make([]map[string]map[string]bool, 0, len(byArchitecture))

	for _, indexes := range byArchitecture {
		versions := map[string]map[string]bool{}

		for _, index := range indexes {
			if index == nil {
				return nil, errors.New("a repository has no index")
			}

			for _, p := range index.Packages() {
				if versions[p.Name] == nil {
					versions[p.Name] = map[string]bool{}
				}

				versions[p.Name][p.Version] = true
			}
		}

		if len(versions) == 0 {
			return nil, errors.New("an architecture's indexes hold no package")
		}

		has = append(has, versions)
	}

	var out []string

	for _, name := range names {
		for _, version := range slices.Sorted(maps.Keys(has[0][name])) {
			if !slices.ContainsFunc(has, func(versions map[string]map[string]bool) bool {
				return !versions[name][version]
			}) {
				out = append(out, name+"="+version)
			}
		}
	}

	return out, nil
}
