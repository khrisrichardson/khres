// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package releases

import (
	"context"
	"fmt"
	"net/http"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/fetch"
)

const (
	// maxAsset bounds a file read to hash it: GitHub takes none of 2 GiB or more.
	maxAsset = 2 << 30
	// maxSums bounds a file that lists checksums, a line for each of a release's
	// files.
	maxSums = 1 << 20
	// sumTimeout bounds the reading of one file and of what lists its checksum.
	sumTimeout = 15 * time.Minute
)

// Sums are the sha256 digests of one file of a release, sha256:<hex>.
type Sums struct {
	// Digest is that of the bytes GitHub serves, read and hashed here.
	Digest string
	// Listed are those that say what the bytes should be.
	Listed []Listed
}

// Listed is the digest that something other than a file itself gives for it.
type Listed struct {
	// By names what lists it: GitHub's API, or a file of the release.
	By, Digest string
}

// Sum downloads the file name of the release of repo, owner/name, that tag
// names, and returns its digest and each that is listed for it: the one GitHub
// computed at its upload, and those in the release's own checksum files. found is
// false when there is no such release, or no such file in it. token, when set,
// authenticates the read of the release, as Latest says.
func Sum(
	ctx context.Context, client *http.Client, repo, tag, name, token string,
) (sums Sums, found bool, err error) {
	ctx, cancel := context.WithTimeout(ctx, sumTimeout)
	defer cancel()

	r, found, err := ByTag(ctx, client, repo, tag, token)
	if err != nil || !found {
		return Sums{}, false, err
	}

	at := slices.IndexFunc(r.Assets, func(a Asset) bool { return a.Name == name })
	if at < 0 {
		return Sums{}, false, nil
	}

	if ValidDigest(r.Assets[at].Digest) {
		sums.Listed = append(sums.Listed, Listed{By: "GitHub", Digest: r.Assets[at].Digest})
	}

	for _, a := range r.sumFiles(name) {
		var body []byte
		if body, _, err = fetch.Get(ctx, client, a.URL, nil, maxSums); err != nil {
			return Sums{}, false, fmt.Errorf("read the checksums of %s: %w", name, err)
		}

		for _, digest := range listedIn(string(body), a.Name, name) {
			sums.Listed = append(sums.Listed, Listed{By: a.Name, Digest: digest})
		}
	}

	if sums.Digest, err = fetch.SHA256(ctx, client, r.Assets[at].URL, maxAsset); err != nil {
		return Sums{}, false, err
	}

	return sums, true, nil
}

var (
	// sumFile finds the name of a file that lists checksums, such as SHA256SUMS,
	// checksums.txt and x.tar.gz.sha256.
	sumFile = regexp.MustCompile(`(?i)sha256|checksum`)
	// signs finds the name of a file that signs or attests another, whatever that
	// one lists.
	signs = regexp.MustCompile(
		`(?i)\.(?:sig|asc|gpg|minisig|pem|cert|crt|json|jsonl|bundle|sigstore)$`)
	// hash is a SHA-256 in hexadecimal.
	hash = regexp.MustCompile(`^[0-9A-Fa-f]{64}$`)
	// tagged is a line of a checksum file that names its algorithm, as
	// SHA256 (x.tar.gz) = <hex>.
	tagged = regexp.MustCompile(`^SHA256 \((.+)\) = ([0-9A-Fa-f]{64})$`)
)

// sumFiles returns r's files that may list the checksum of the file name, which
// leaves out one named for another file, as y.sha256 is for y.
func (r *Release) sumFiles(name string) []Asset {
	return slices.DeleteFunc(slices.Clone(r.Assets), func(a Asset) bool {
		if a.Name == name || !sumFile.MatchString(a.Name) || signs.MatchString(a.Name) {
			return true
		}

		return !strings.HasPrefix(a.Name, name+".") &&
			slices.ContainsFunc(r.Assets, func(other Asset) bool {
				return other.Name != name && strings.HasPrefix(a.Name, other.Name+".")
			})
	})
}

// listedIn returns the digests that contents, a release's checksum file, lists for
// the file name: on a line with its name, or alone in a file named for it, as
// name.sha256.
func listedIn(contents, file, name string) []string {
	var digests []string

	for line := range strings.Lines(contents) {
		line = strings.TrimSpace(line)
		sum, of, _ := strings.Cut(line, " ")

		if m := tagged.FindStringSubmatch(line); m != nil {
			of, sum = m[1], m[2]
		}

		// Before a name, * marks a file read as bytes.
		of = path.Base(strings.TrimPrefix(strings.TrimSpace(of), "*"))

		alone := of == "." && strings.HasPrefix(file, name+".")
		if hash.MatchString(sum) && (of == name || alone) {
			digests = append(digests, "sha256:"+strings.ToLower(sum))
		}
	}

	return digests
}
