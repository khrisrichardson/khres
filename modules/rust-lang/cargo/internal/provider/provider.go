// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package provider reads crate versions from the crates.io index.
package provider

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/fetch"
	kversion "github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/version"
	"github.com/khrisrichardson/khres/modules/rust-lang/cargo/api/v1alpha1"
)

const (
	// DefaultIndex is the sparse index of crates.io, the one cargo reads.
	DefaultIndex = v1alpha1.Index
	// maxIndexFile caps a crate's index file, one line per published version.
	maxIndexFile = 64 << 20
	// timeout bounds one index request.
	timeout = 30 * time.Second
)

// Metadata is one available version of a crate.
type Metadata struct {
	Name    string
	Version string
	// Published is when the version was published, the zero time when the index
	// does not say, as for one published before it recorded the time.
	Published time.Time
}

// GetMetadata returns the setter values keyed by suffix; each key starts with its
// separator, and the caller prefixes it with the engine name.
func (m *Metadata) GetMetadata() map[string]string {
	return map[string]string{
		v1alpha1.SuffixName: m.Name,
	}
}

// Lister lists the versions of a crate.
type Lister interface {
	List(ctx context.Context, c *v1alpha1.Crate) ([]*Metadata, error)
}

// Index lists versions from a crate index over cargo's sparse protocol.
type Index struct {
	// URL is the sparse index, DefaultIndex when empty.
	URL string
}

// entry is the part of an index line the lister reads.
type entry struct {
	Name    string `json:"name"`
	Version string `json:"vers"`
	// Yanked reports a version its owners withdrew; cargo never selects one.
	Yanked bool `json:"yanked"`
	// Pubtime is when the version was published, absent from older lines.
	Pubtime time.Time `json:"pubtime"`
}

// List returns every version of crate c the index has, except yanked ones. For a crate
// whose every version is yanked, the error is a kversion.WithdrawnError.
func (x *Index) List(ctx context.Context, c *v1alpha1.Crate) ([]*Metadata, error) {
	entries, err := x.entries(ctx, c.Name)
	if err != nil {
		return nil, err
	}

	if len(entries) == 0 {
		return nil, errors.New("crates.io index: " + c.Name + " has no versions")
	}

	var out []*Metadata

	for _, e := range entries {
		if !e.Yanked {
			out = append(out, &Metadata{Name: e.Name, Version: e.Version, Published: e.Pubtime})
		}
	}

	if len(out) == 0 {
		return nil, &kversion.WithdrawnError{Detail: "every version is yanked"}
	}

	return out, nil
}

// Yanked reports whether the owners of the crate name withdrew version, and in ok
// whether the index has it. Its error is fetch.ErrNotFound when the index has no
// such crate.
func (x *Index) Yanked(ctx context.Context, name, version string) (yanked, ok bool, err error) {
	versions, err := x.Versions(ctx, name)
	had, ok := versions[version]

	return had.Yanked, ok, err
}

// Version is a version that the index has of a crate.
type Version struct {
	// Yanked is whether its owners withdrew it.
	Yanked bool
	// At is when it was published, or the zero time when the index doesn't say.
	At time.Time
}

// Versions returns every version that the index has of the crate name. Its error is
// fetch.ErrNotFound when the index has no such crate.
func (x *Index) Versions(ctx context.Context, name string) (map[string]Version, error) {
	entries, err := x.entries(ctx, name)
	if err != nil {
		return nil, err
	}

	versions := make(map[string]Version, len(entries))
	for _, e := range entries {
		versions[e.Version] = Version{Yanked: e.Yanked, At: e.Pubtime}
	}

	return versions, nil
}

// entries returns the index's lines for the crate name.
func (x *Index) entries(ctx context.Context, name string) ([]entry, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	target := strings.TrimSuffix(cmp.Or(x.URL, DefaultIndex), "/") + "/" + v1alpha1.IndexPath(name)

	header := http.Header{}
	if agent := userAgent(); agent != "" {
		header.Set("User-Agent", agent)
	}

	body, _, err := fetch.Get(ctx, fetch.RetryClient, target, header, maxIndexFile)
	if errors.Is(err, fetch.ErrNotFound) {
		return nil, fmt.Errorf("crates.io index: no crate %s: %w", name, err)
	}

	if err != nil {
		return nil, fmt.Errorf("crates.io index: %w", err)
	}

	var out []entry

	scanner := bufio.NewScanner(bytes.NewReader(body))
	scanner.Buffer(nil, maxIndexFile)

	for scanner.Scan() {
		var e entry
		if err := json.Unmarshal(scanner.Bytes(), &e); err != nil {
			return nil, fmt.Errorf("crates.io index: %s: %w", name, err)
		}

		out = append(out, e)
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("crates.io index: %s: %w", name, err)
	}

	return out, nil
}

// userAgent names this client to crates.io, as its crawler policy asks: by the
// running program's main module, as userAgentOf names it, so a program built
// from another module names that one. A program without build information
// sends Go's default.
func userAgent() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}

	return userAgentOf(info.Main)
}

// userAgentOf returns the name of a client whose main module is m: its path
// and version, as go version -m prints them, or "" for a module with no path.
func userAgentOf(m debug.Module) string {
	if m.Path == "" {
		return ""
	}

	return strings.TrimSpace(m.Path + " " + m.Version)
}
