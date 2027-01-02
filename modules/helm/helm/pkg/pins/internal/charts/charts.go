// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package charts reads what a server of Helm charts says of one, by the index that it serves,
// and the archive that the index names.
package charts

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	yaml "go.yaml.in/yaml/v3"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/fetch"
)

const (
	// index is the file of a server that lists its charts.
	index = "index.yaml"
	// largestIndex and largestArchive cap what is read of each.
	largestIndex, largestArchive = 128 << 20, 128 << 20
	// timeout bounds the requests about one version.
	timeout = 5 * time.Minute
)

// ErrNoServer is why an address is that of no server of charts.
var ErrNoServer = errors.New("it is no address by https, with no login, of a server of charts: a " +
	"chart in a registry of images is pinned as one, by pkg:oci")

// Server is a server of Helm charts.
type Server struct {
	// URL is its address, which its index is under.
	URL string
	// Client asks it, or fetch.RetryClient when nil.
	Client *http.Client
}

// Version is what the index of a server says of one version of a chart.
type Version struct {
	Version string `yaml:"version"`
	// Deprecated is whether the chart was deprecated at this version.
	Deprecated bool `yaml:"deprecated"`
	// URLs are where its archive is, each in full or below the server's address, and Digest is
	// the archive's sha256 in hex.
	URLs   []string `yaml:"urls"`
	Digest string   `yaml:"digest"`
}

// Version returns what the index of s says of version of the chart name, and false when it
// has no such version. Its error is fetch.ErrNotFound when it has no such chart.
func (s *Server) Version(ctx context.Context, name, version string) (Version, bool, error) {
	at, err := s.address()
	if err != nil {
		return Version{}, false, err
	}

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	from := at.JoinPath(index).String()

	body, _, err := fetch.Get(ctx, s.Client, from, nil, largestIndex)
	if errors.Is(err, fetch.ErrNotFound) {
		// A server with no index says nothing of the chart.
		return Version{}, false, fmt.Errorf("%s has no index of charts", from)
	}

	if err != nil {
		return Version{}, false, fmt.Errorf("read the index of charts: %w", err)
	}

	var read struct {
		Entries map[string][]Version `yaml:"entries"`
	}

	if err := yaml.Unmarshal(body, &read); err != nil {
		return Version{}, false, fmt.Errorf("read %s: %w", from, err)
	}

	if read.Entries == nil {
		return Version{}, false, fmt.Errorf("%s has no entries, so it is no index of charts", from)
	}

	versions, ok := read.Entries[name]
	if !ok {
		return Version{}, false, fmt.Errorf("the chart %s of %s: %w", name, from, fetch.ErrNotFound)
	}

	i := slices.IndexFunc(versions, func(v Version) bool { return v.Version == version })
	if i < 0 {
		return Version{}, false, nil
	}

	return versions[i], true, nil
}

// Altered returns why the archive of v, which the index of s has, is not known to be the one
// that the index lists, or nothing when its digest is the one there. The archive may be at
// another host.
func (s *Server) Altered(ctx context.Context, v *Version) (why string, err error) {
	if v.Digest == "" {
		return "its index has no digest of it, so nothing says what its archive is to hold", nil
	}

	at, err := s.address()
	if err != nil {
		return "", err
	}

	archive, ok := archiveOf(at, v.URLs)
	if !ok {
		return "its index names no archive of it that is read by https", nil
	}

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	digest, err := fetch.SHA256(ctx, s.Client, archive, largestArchive)
	if errors.Is(err, fetch.ErrNotFound) {
		return archive + ", where its index says that its archive is, has none", nil
	}

	if err != nil {
		return "", fmt.Errorf("read the archive of the chart: %w", err)
	}

	listed := "sha256:" + strings.ToLower(strings.TrimPrefix(v.Digest, "sha256:"))
	if digest != listed {
		return fmt.Sprintf("its archive at %s has the digest %s, and its index lists %s", archive,
			digest, listed), nil
	}

	return "", nil
}

// address returns the address of s.
func (s *Server) address() (*url.URL, error) {
	at, err := url.Parse(s.URL)
	if err != nil || at.Scheme != "https" || at.Host == "" || at.User != nil {
		return nil, ErrNoServer
	}

	return at, nil
}

// archiveOf returns the first of urls that is read by https, each in full or below server, and
// false when none is.
func archiveOf(server *url.URL, urls []string) (string, bool) {
	// What is below the address is below all of its path.
	base := server.JoinPath("/")

	for _, written := range urls {
		at, err := base.Parse(written)
		if err == nil && at.Scheme == "https" && at.Host != "" && at.User == nil {
			return at.String(), true
		}
	}

	return "", false
}
