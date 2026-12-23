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
