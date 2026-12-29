// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package provider reads the releases of the CodeRabbit CLI from where CodeRabbit
// serves them: latest/VERSION names the newest, and its SHA256SUMS the digest of
// each archive.
package provider

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/khrisrichardson/khres/modules/coderabbitai/coderabbit/api/v1alpha1"
	"github.com/khrisrichardson/khres/modules/golang/go/pkg/fetch"
)

const (
	// timeout bounds the reads of one release.
	timeout = 2 * time.Minute
	// sumTimeout bounds the reading of one archive and of its release's SHA256SUMS.
	sumTimeout = 15 * time.Minute
	// maxArchive bounds an archive read to hash it.
	maxArchive = 2 << 30
	// maxSize bounds a file the provider reads whole, VERSION or SHA256SUMS.
	maxSize = 1 << 16
)

// Metadata is one release, and the digest of its archive.
type Metadata struct {
	// Tag is the release's version, which the policy compares.
	Tag string
	// Digest is the sha256 digest SHA256SUMS records of the archive, sha256:<hex>.
	Digest string
	// Published is when the archive was published, as its Last-Modified says.
	Published time.Time
}

// GetMetadata returns the setter values keyed by suffix; each key starts with its
// separator, and the caller prefixes it with the engine name. The setter's bare value is
// version@digest.
func (m *Metadata) GetMetadata() map[string]string {
	return map[string]string{
		v1alpha1.SuffixTag:    m.Tag,
		v1alpha1.SuffixDigest: m.Digest,
	}
}

// Lister lists the releases of the CodeRabbit CLI that have the archive.
type Lister interface {
	List(ctx context.Context, r *v1alpha1.Release) ([]*Metadata, error)
}

// HTTP reads releases from where CodeRabbit serves them.
type HTTP struct {
	// Client sends the requests, fetch.RetryClient when nil.
	Client *http.Client
	// Releases is where the releases are served, v1alpha1.Releases when empty.
	Releases string
}

// List returns the newest release, which is the only one CodeRabbit names, with
// the digest SHA256SUMS records of r's archive. A release with no such archive,
// or whose SHA256SUMS records no sha256 digest of it, fails.
func (h *HTTP) List(ctx context.Context, r *v1alpha1.Release) ([]*Metadata, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	base := cmp.Or(h.Releases, v1alpha1.Releases)
	client := cmp.Or(h.Client, fetch.RetryClient)

	latest, _, err := fetch.Get(ctx, client, base+"/latest/VERSION", nil, maxSize)
	if err != nil {
		return nil, err
	}

	tag := strings.TrimSpace(string(latest))
	if !validVersion(tag) {
		return nil, fmt.Errorf("%s/latest/VERSION names no version: %q", base, latest)
	}

	sums, _, err := fetch.Get(ctx, client, base+"/"+tag+"/SHA256SUMS", nil, maxSize)
	if err != nil {
		return nil, err
	}

	digest, err := digestOf(sums, r.Archive)
	if err != nil {
		return nil, fmt.Errorf("%s/%s/SHA256SUMS: %w", base, tag, err)
	}

	published, err := lastModified(ctx, client, base+"/"+tag+"/"+r.Archive)
	if err != nil {
		return nil, err
	}

	return []*Metadata{{Tag: tag, Digest: digest, Published: published}}, nil
}

// Sum downloads archive of the release version and returns the digest of the bytes
// served, sha256:<hex>, and the one the release's SHA256SUMS records of it. found is
// false when the release, or the archive in it, does not exist. A release whose
// SHA256SUMS can't be read, or records no digest of the archive, fails.
func (h *HTTP) Sum(
	ctx context.Context, version, archive string,
) (digest, recorded string, found bool, err error) {
	if !validVersion(version) || !v1alpha1.ValidArchive(archive) {
		return "", "", false, fmt.Errorf("%q of release %q names no archive", archive, version)
	}

	ctx, cancel := context.WithTimeout(ctx, sumTimeout)
	defer cancel()

	client := cmp.Or(h.Client, fetch.RetryClient)
	release := cmp.Or(h.Releases, v1alpha1.Releases) + "/" + version

	digest, err = fetch.SHA256(ctx, client, release+"/"+archive, maxArchive)
	if errors.Is(err, fetch.ErrNotFound) {
		return "", "", false, nil
	}

	if err != nil {
		return "", "", false, err
	}

	sums, _, err := fetch.Get(ctx, client, release+"/SHA256SUMS", nil, maxSize)
	if err != nil {
		return "", "", false, err
	}

	recorded, err = digestOf(sums, archive)
	if err != nil {
		return "", "", false, fmt.Errorf("%s/SHA256SUMS: %w", release, err)
	}

	return digest, recorded, true, nil
}

// PublishedAt returns when archive of the release version was published, as its
// Last-Modified says.
func (h *HTTP) PublishedAt(ctx context.Context, version, archive string) (time.Time, error) {
	if !validVersion(version) || !v1alpha1.ValidArchive(archive) {
		return time.Time{}, fmt.Errorf("%q of release %q names no archive", archive, version)
	}

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	return lastModified(ctx, cmp.Or(h.Client, fetch.RetryClient),
		cmp.Or(h.Releases, v1alpha1.Releases)+"/"+version+"/"+archive)
}

// validVersion reports whether version can name a release: one path element.
func validVersion(version string) bool {
	return version != "" && version != "." && version != ".." &&
		!strings.ContainsAny(version, "/\\?#% \t\n")
}

// lastModified returns when rawURL was last modified, from a HEAD's
// Last-Modified, which the release-age floor reads as when it was published.
func lastModified(ctx context.Context, client *http.Client, rawURL string) (time.Time, error) {
	resp, err := head(ctx, client, rawURL)
	if err != nil {
		return time.Time{}, err
	}

	_ = resp.Body.Close()

	t, err := http.ParseTime(resp.Header.Get("Last-Modified"))
	if err != nil {
		return time.Time{}, fmt.Errorf("%s has no Last-Modified to date its release: %w", rawURL, err)
	}

	return t, nil
}

// head sends a HEAD to rawURL, failing on any status but 200.
func head(ctx context.Context, client *http.Client, rawURL string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, rawURL, http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("prepare the request: %w", err)
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("HEAD %s: %w", rawURL, err)
	}

	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()

		return nil, fmt.Errorf("HEAD %s: %s", rawURL, resp.Status)
	}

	return resp, nil
}

// digestOf returns the sha256 digest a SHA256SUMS file records of archive, as
// sha256:<hex>. Its lines are "<hex>  ./<name>", as sha256sum writes them; the
// name may also be bare.
func digestOf(sums []byte, archive string) (string, error) {
	scanner := bufio.NewScanner(bytes.NewReader(sums))
	for scanner.Scan() {
		sum, name, ok := strings.Cut(scanner.Text(), "  ")
		if !ok || strings.TrimPrefix(name, "./") != archive {
			continue
		}

		if b, err := hex.DecodeString(sum); err != nil || len(b) != 32 {
			return "", fmt.Errorf("%s has no sha256 digest: %q", archive, sum)
		}

		return "sha256:" + strings.ToLower(sum), nil
	}

	return "", fmt.Errorf("records no digest of %s", archive)
}
