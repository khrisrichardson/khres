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
	"strings"
	"time"

	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/core"
	"github.com/khrisrichardson/khres/toolchains/rust-lang/cargo/api/v1alpha1"
)

const (
	// DefaultIndex is the sparse index of crates.io, the one cargo reads.
	DefaultIndex = "https://index.crates.io"
	// maxIndexFile caps a crate's index file, one line per published version.
	maxIndexFile = 64 << 20
	// timeout bounds one index request.
	timeout = 30 * time.Second
	// userAgent names this client to crates.io, as its crawler policy asks.
	userAgent = "khres rust-lang/cargo"
)

// Metadata is one available version of a crate.
type Metadata struct {
	Name    string
	Version string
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
	// Client sends the requests, core.RetryClient when nil.
	Client *http.Client
}

// entry is the part of an index line the lister reads.
type entry struct {
	Name    string `json:"name"`
	Version string `json:"vers"`
	// Yanked reports a version its owners withdrew; cargo never selects one.
	Yanked bool `json:"yanked"`
}

// List returns every version of crate c the index has, except yanked ones.
func (x *Index) List(ctx context.Context, c *v1alpha1.Crate) ([]*Metadata, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	target := strings.TrimSuffix(cmp.Or(x.URL, DefaultIndex), "/") + "/" + Path(c.Name)
	body, _, err := core.Get(ctx, x.Client, target, http.Header{"User-Agent": {userAgent}},
		maxIndexFile)
	if errors.Is(err, core.ErrNotFound) {
		return nil, fmt.Errorf("crates.io index: no crate %s", c.Name)
	}
	if err != nil {
		return nil, fmt.Errorf("crates.io index: %w", err)
	}

	var out []*Metadata
	scanner := bufio.NewScanner(bytes.NewReader(body))
	scanner.Buffer(nil, maxIndexFile)
	for scanner.Scan() {
		var e entry
		if err := json.Unmarshal(scanner.Bytes(), &e); err != nil {
			return nil, fmt.Errorf("crates.io index: %s: %w", c.Name, err)
		}
		if e.Yanked {
			continue
		}
		out = append(out, &Metadata{Name: e.Name, Version: e.Version})
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("crates.io index: %s: %w", c.Name, err)
	}
	if len(out) == 0 {
		return nil, errors.New("crates.io index: " + c.Name + " has no versions that are not yanked")
	}
	return out, nil
}

// Path is the path of a crate's file in a sparse index, as cargo computes it from the
// lower-cased name: 1/a, 2/ab, 3/a/abc, and ab/cd/abcd for longer names.
func Path(name string) string {
	n := strings.ToLower(name)
	switch len(n) {
	case 0:
		return ""
	case 1, 2:
		return fmt.Sprintf("%d/%s", len(n), n)
	case 3:
		return "3/" + n[:1] + "/" + n
	default:
		return n[:2] + "/" + n[2:4] + "/" + n
	}
}
