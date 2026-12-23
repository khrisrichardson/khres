// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package apply

import (
	"context"
	"fmt"
)

// ReadReleaseFile reads a file of a GitHub release, and the release with token
// unless it is empty, and returns the file's digests, and false when there is no
// such release or no such file in it.
type ReadReleaseFile func(
	ctx context.Context, file ReleaseFile, token string,
) (sums Sums, ok bool, err error)

// releaseFileReaders are what RegisterReleaseFiles registers.
var releaseFileReaders []ReadReleaseFile

// RegisterReleaseFiles registers what reads the files of GitHub releases, so
// this package needs no client of GitHub. The package that reads them calls it in
// its init.
func RegisterReleaseFiles(read ReadReleaseFile) {
	releaseFileReaders = append(releaseFileReaders, read)
}

// ReleaseFiles returns what looks up the files of GitHub releases with token, for
// Lookups.File. It asks the one reader registered, and cannot say when there is
// none, or another whose answer could differ.
func ReleaseFiles(
	token string,
) func(ctx context.Context, file ReleaseFile) (sums Sums, ok bool, err error) {
	return func(ctx context.Context, file ReleaseFile) (Sums, bool, error) {
		if n := len(releaseFileReaders); n != 1 {
			return Sums{}, false, fmt.Errorf(
				"%d packages register what reads the files of GitHub releases, want one", n)
		}

		return releaseFileReaders[0](ctx, file, token)
	}
}

// Standing is how a version of a package stands at its source. Both fields are
// empty for one that is published and in good standing.
type Standing struct {
	// Missing is why the source does not have the version.
	Missing string
	// Withdrawn is why its publisher tells people not to use it, though the source
	// still has it.
	Withdrawn string
}

// ReadVersion returns how version of the package name stands at its source. Its
// error is why the source cannot say.
type ReadVersion func(ctx context.Context, name, version string) (Standing, error)

// versionReader is what reads the packages whose purls start with prefix.
type versionReader struct {
	prefix string
	read   ReadVersion
}

// versionReaders are what RegisterVersions registers.
var versionReaders []versionReader

// RegisterVersions registers what reads the versions of the packages whose purls
// start with prefix, as pkg:npm/, which read gets the rest of, unescaped. The
// package that knows their source calls it in its init.
func RegisterVersions(prefix string, read ReadVersion) {
	versionReaders = append(versionReaders, versionReader{prefix: prefix, read: read})
}

// RegisteredVersions returns what reads the versions of packages, by the start of
// their purls, for Lookups.Versions. One that two packages register cannot say,
// since their answers could differ.
func RegisteredVersions() map[string]ReadVersion {
	out := map[string]ReadVersion{}

	for _, r := range versionReaders {
		if _, ok := out[r.prefix]; ok {
			out[r.prefix] = func(context.Context, string, string) (Standing, error) {
				return Standing{}, fmt.Errorf("two packages register what reads the versions of %s",
					r.prefix)
			}

			continue
		}

		out[r.prefix] = r.read
	}

	return out
}
