// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package releases reads GitHub releases through GitHub's REST API.
//
// It is a Go package, not a Dagger module, so the cli/cli transformer
// reads releases in process, with no CLI in its image, and any other Go code
// that decides from a project's releases needs no Dagger call to read them.
package releases

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/fetch"
)

// api is the GitHub REST API's root.
const api = "https://api.github.com"

// maxResponse bounds a response read: a page of 100 releases with their assets
// is a few hundred kilobytes.
const maxResponse = 16 << 20

// Release is the part of a GitHub release this package reads.
type Release struct {
	TagName    string  `json:"tag_name"`
	Draft      bool    `json:"draft"`
	Prerelease bool    `json:"prerelease"`
	Assets     []Asset `json:"assets"`
	// PublishedAt is when the release was published, the zero time for a draft.
	PublishedAt time.Time `json:"published_at"`
}

// Asset is a file a release publishes, with the digest GitHub computed for it,
// such as sha256:..., when it has one.
type Asset struct {
	Name   string `json:"name"`
	Digest string `json:"digest"`
	// URL is where GitHub serves the file.
	URL string `json:"browser_download_url"`
}

// sha256Digest is a digest as GitHub writes it: sha256: and 64 lower-case
// hexadecimal digits.
var sha256Digest = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// ValidDigest reports whether d is a sha256 digest, sha256:<64 hex>, the one
// form a pin may hold.
func ValidDigest(d string) bool {
	return sha256Digest.MatchString(d)
}

// Latest returns the latest release of repo, owner/name, with found false
// when repo publishes none, which GitHub answers with a 404, and which is not
// a failure to read it. token, when set, authenticates the read, which GitHub
// otherwise limits to 60 an hour.
func Latest(
	ctx context.Context, client *http.Client, repo, token string,
) (r Release, found bool, err error) {
	address := api + "/repos/" + repo + "/releases/latest"
	found, _, err = get(ctx, client, address, token, &r)

	return r, found, err
}

// ByTag returns the release of repo, owner/name, that tag names, whether or not
// a later one is out, with found false when repo publishes none at tag. token,
// when set, authenticates the read, as Latest says.
func ByTag(
	ctx context.Context, client *http.Client, repo, tag, token string,
) (r Release, found bool, err error) {
	address := api + "/repos/" + repo + "/releases/tags/" + url.PathEscape(tag)
	found, _, err = get(ctx, client, address, token, &r)

	return r, found, err
}

// List returns every release of repo, owner/name, drafts included, newest
// first, reading GitHub's pages of them in turn. token, when set, authenticates
// the reads, which GitHub otherwise limits to 60 an hour.
func List(ctx context.Context, client *http.Client, repo, token string) ([]Release, error) {
	var all []Release

	address := api + "/repos/" + repo + "/releases?per_page=100"
	for address != "" {
		var page []Release

		found, next, err := get(ctx, client, address, token, &page)
		if err != nil {
			return nil, err
		}

		if !found {
			return nil, fmt.Errorf("%s: no such repository", repo)
		}

		all = append(all, page...)
		address = next
	}

	return all, nil
}

// get reads the JSON at address into v, with found false on a 404, and returns
// the address of the next page, empty on the last.
func get(
	ctx context.Context, client *http.Client, address, token string, v any,
) (found bool, next string, err error) {
	header := http.Header{"Accept": {"application/vnd.github+json"}}
	if token != "" {
		header.Set("Authorization", "Bearer "+token)
	}

	body, respHeader, err := fetch.Get(ctx, client, address, header, maxResponse)
	if errors.Is(err, fetch.ErrNotFound) {
		return false, "", nil
	}

	if err != nil {
		return false, "", err
	}

	if err = json.Unmarshal(body, v); err != nil {
		return false, "", fmt.Errorf("parse %s: %w", address, err)
	}

	next, err = nextPage(respHeader.Get("Link"))

	return true, next, err
}

// nextLink is the next page's entry of a Link header.
var nextLink = regexp.MustCompile(`<([^>]+)>;\s*rel="next"`)

// nextPage returns the address of the next page a Link header names, empty
// when there is none. One outside the API fails, so a token is sent nowhere
// else.
func nextPage(link string) (string, error) {
	m := nextLink.FindStringSubmatch(link)
	if m == nil {
		return "", nil
	}

	if !strings.HasPrefix(m[1], api+"/") {
		return "", fmt.Errorf("a next page outside %s: %s", api, m[1])
	}

	return m[1], nil
}

// Digests returns the sha256 digest of each of r's assets that has one, by
// name.
func (r *Release) Digests() map[string]string {
	digests := map[string]string{}

	for _, a := range r.Assets {
		if ValidDigest(a.Digest) {
			digests[a.Name] = a.Digest
		}
	}

	return digests
}
