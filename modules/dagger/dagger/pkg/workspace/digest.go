// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"bufio"
	"bytes"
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

// PinnedDigest returns the tag and the digest, <algorithm>:<hex>, that setter, a
// bare setter, pins in env, as tag@<algorithm>:<hex>, as a release asset is
// pinned by its release and the SHA-256 of its content.
func PinnedDigest(env []byte, setter string) (tag, digest string, err error) {
	value, err := Pinned(env, setter)
	if err != nil {
		return "", "", err
	}

	if tag, digest, err = SplitDigest(value); err != nil {
		return "", "", InEnv(fmt.Errorf("${%s}: %w", setter, err))
	}

	return tag, digest, nil
}

// PinnedCommit returns the tag and the commit that setter, a Git setter, pins in
// env, the contents of a YAML file of pins such as a module's env.yaml, written
// as ${setter}@sha1:${setter?ref/hash/string}: the tag a build is of, and the
// object ID of the commit it checks out, without its algorithm, as git and
// Dagger take one. It fails unless exactly one value is pinned that way.
func PinnedCommit(env []byte, setter string) (tag, commit string, err error) {
	var found []string

	lines := bufio.NewScanner(bytes.NewReader(env))
	for lines.Scan() {
		pins, ok := ParsePins(lines.Text())
		if ok && len(pins) == 2 && isCommitTemplate(pins[0].Template, setter) {
			found = append(found, pins[0].Value)
		}
	}

	if lines.Err() != nil {
		return "", "", InEnv(lines.Err())
	}

	if len(found) != 1 {
		return "", "", InEnv(pinOnce(len(found),
			"${"+setter+"}@sha1:${"+setter+commitSuffix+"}"))
	}

	tag, digest, err := SplitDigest(found[0])
	if err != nil {
		return "", "", InEnv(fmt.Errorf("${%s}: %w", setter, err))
	}

	_, commit, _ = strings.Cut(digest, ":")

	return tag, commit, nil
}

// isCommitTemplate reports whether template pins setter's tag and commit:
// ${setter}@<algorithm>:${setter?ref/hash/string}.
func isCommitTemplate(template, setter string) bool {
	for algorithm := range digestLengths {
		if template == "${"+setter+"}@"+algorithm+":${"+setter+commitSuffix+"}" {
			return true
		}
	}

	return false
}
