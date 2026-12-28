// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package pins

import (
	"fmt"
	"strings"
)

// digestLengths are the lengths, in hex digits, of the digests a pin names after
// its tag, by algorithm: a Git commit's SHA-1 object ID, or the SHA-256 of a file,
// an image or a commit of a SHA-256 repository.
var digestLengths = map[string]int{"sha1": 40, "sha256": 64}

// commitSuffix is the setter suffix a Git commit's object ID is pinned under.
const commitSuffix = "?ref/hash/string"

// SplitDigest splits a pin's value, tag@<algorithm>:<hex>, into the tag and the
// digest, <algorithm>:<hex>, as an image or a release asset is pinned by tag and
// digest, and a source build by tag and commit. It fails unless the algorithm is
// sha1 or sha256 and the hex is lower-case and as long as that algorithm's, so a
// digest whose prefix and length disagree is never read as either.
func SplitDigest(value string) (tag, digest string, err error) {
	tag, digest, ok := strings.Cut(value, "@")
	if !ok || tag == "" {
		return "", "", fmt.Errorf("%q is not tag@<algorithm>:<hex>", value)
	}

	algorithm, hex, ok := strings.Cut(digest, ":")

	want, known := digestLengths[algorithm]
	if !ok || !known {
		return "", "", fmt.Errorf("%q names no sha1 or sha256 digest after its tag", value)
	}

	if len(hex) != want || strings.Trim(hex, "0123456789abcdef") != "" {
		return "", "", fmt.Errorf("%q: a %s digest is %d lower-case hex digits", value, algorithm, want)
	}

	return tag, digest, nil
}
