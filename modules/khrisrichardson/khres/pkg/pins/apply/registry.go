// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package apply

import (
	"context"
	"fmt"
	"time"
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

// ReadArchive reads the archive at address, which names the newest release's, as it
// is at version, and returns its digests, and false when there is no such version
// of it.
type ReadArchive func(
	ctx context.Context, address, version string,
) (sums Sums, ok bool, err error)

// archiveReader is what reads the archives that host serves.
type archiveReader struct {
	host string
	read ReadArchive
}

// archiveReaders are what RegisterArchives registers.
var archiveReaders []archiveReader

// RegisterArchives registers what reads the archives that host, as
// cli.example.com, serves over HTTPS. The package that knows how the host lays out
// its releases calls it in its init.
func RegisterArchives(host string, read ReadArchive) {
	archiveReaders = append(archiveReaders, archiveReader{host: host, read: read})
}

// RegisteredArchives returns what reads archives, by the host that serves them, for
// Lookups.Archives. One that two packages register cannot say, since their answers
// could differ.
func RegisteredArchives() map[string]ReadArchive {
	out := map[string]ReadArchive{}

	for _, r := range archiveReaders {
		if _, ok := out[r.host]; ok {
			out[r.host] = func(context.Context, string, string) (Sums, bool, error) {
				return Sums{}, false, fmt.Errorf("two packages register what reads the archives of %s",
					r.host)
			}

			continue
		}

		out[r.host] = r.read
	}

	return out
}

// ReadArchiveDate returns when the archive at address, which names the newest release's, was
// published at version. Its error is why the host cannot say.
type ReadArchiveDate func(ctx context.Context, address, version string) (time.Time, error)

// archiveDater is what dates the archives that host serves.
type archiveDater struct {
	host string
	read ReadArchiveDate
}

// archiveDaters are what RegisterArchiveDates registers.
var archiveDaters []archiveDater

// RegisterArchiveDates registers what says when the archives that host serves were
// published, as RegisterArchives does what reads them. A lookup asks it, for a host that
// no source of versions dates.
func RegisterArchiveDates(host string, read ReadArchiveDate) {
	archiveDaters = append(archiveDaters, archiveDater{host: host, read: read})
}

// RegisteredArchiveDates returns what dates archives, by the host that serves them. One
// that two packages register cannot say, since their answers could differ.
func RegisteredArchiveDates() map[string]ReadArchiveDate {
	out := map[string]ReadArchiveDate{}

	for _, r := range archiveDaters {
		if _, ok := out[r.host]; ok {
			out[r.host] = func(context.Context, string, string) (time.Time, error) {
				return time.Time{}, fmt.Errorf("two packages register what dates the archives of %s",
					r.host)
			}

			continue
		}

		out[r.host] = r.read
	}

	return out
}

// ReadBuildDate returns when image, a repository with a tag or a digest, says it was
// built, and the zero time when it states no date that can be one. Its error is why
// the registry cannot say.
type ReadBuildDate func(ctx context.Context, image string) (time.Time, error)

// buildDateReaders are what RegisterBuildDates registers.
var buildDateReaders []ReadBuildDate

// RegisterBuildDates registers what reads the build dates of images, so this package
// needs no client of their registries. The package that reads them calls it in its
// init.
func RegisterBuildDates(read ReadBuildDate) {
	buildDateReaders = append(buildDateReaders, read)
}

// BuildDates returns what reads the build date of an image, for what a program gives
// as Lookups.TooNew. It asks the one reader registered, and cannot say when there is
// none, or another whose answer could differ.
func BuildDates() ReadBuildDate {
	return func(ctx context.Context, image string) (time.Time, error) {
		if n := len(buildDateReaders); n != 1 {
			return time.Time{}, fmt.Errorf(
				"%d packages register what reads the build dates of images, want one", n)
		}

		return buildDateReaders[0](ctx, image)
	}
}

// Standing is how a version of a package stands at its source. Every field is
// empty for one that is published and in good standing.
type Standing struct {
	// Missing is why the source does not have the version.
	Missing string
	// Withdrawn is why its publisher tells people not to use it, though the source
	// still has it.
	Withdrawn string
	// Altered is why what the source serves as the version is not known to be what
	// it lists, where a package of its kind is read to tell.
	Altered string
}

// ReadVersion returns how version of the package name stands at its source. The
// name is the rest of a purl, as RegisterVersions says. Its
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
// start with prefix, as pkg:npm/. What read gets for a name is all that follows
// it, unescaped: a name with what the purl says after it, as
// tool?repository_url=https://npm.example.com, where the package is another
// registry's. So read cuts the name at the first ? and asks no registry but the
// one that is named there. The package that knows their source calls it in its
// init.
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
