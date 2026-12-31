// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package registry reads an npm package's install metadata from an npm
// registry.
//
// It is a Go package, not a Dagger module, so Go code that decides from
// a package's versions reads them in process, with no Dagger call.
package registry

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"os"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/Masterminds/semver/v3"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/fetch"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/hosts"
)

const (
	// Default is npm's public registry.
	Default = "https://" + hosts.Npm
	// full asks the registry for the whole package document: beside the install
	// metadata npm itself reads, the versions, their deprecations and executables
	// and the dist-tags, it has when each version was published, which the
	// abbreviated document leaves out.
	full = "application/json"
	// maxDocument caps a package document, which for a large package runs to
	// megabytes.
	maxDocument = 64 << 20
	// timeout bounds one registry request.
	timeout = 30 * time.Second
)

// Registry reads packages from an npm registry over its HTTP API.
type Registry struct {
	// URL is the registry. When empty, npm's own registry setting gives it,
	// from npm_config_registry or NPM_CONFIG_REGISTRY, and Default otherwise.
	URL string
	// Token, when set, authenticates to the registry, as an npm token does;
	// NPM_TOKEN gives it when empty, unless TokenOnly is set.
	Token string
	// TokenOnly has no request carry NPM_TOKEN, which says nothing of whose token it is.
	TokenOnly bool
}

// Document is the part of a package's document that is read.
type Document struct {
	// DistTags maps each dist-tag, such as latest, to the version it names.
	DistTags map[string]string `json:"dist-tags"`
	// Versions holds each published version.
	Versions map[string]Version `json:"versions"`
	// Time maps each version to when it was published, beside the document's
	// created and modified times.
	Time map[string]time.Time `json:"time"`
}

// Version is one published version of a package.
type Version struct {
	// Deprecated is the deprecation message, empty for a version in good
	// standing.
	Deprecated string `json:"deprecated"`
	// Bin maps each executable the version provides to its script.
	Bin map[string]string `json:"bin"`
}

// UnmarshalJSON reads a version as the registry has it. A package with one executable may
// write its script alone, and then the executable has the package's name, without its
// scope. A bin of any other form is one npm links nothing for, so it is none here, and does
// not keep the package's other versions from being read.
func (v *Version) UnmarshalJSON(data []byte) error {
	var written struct {
		Name       string          `json:"name"`
		Deprecated string          `json:"deprecated"`
		Bin        json.RawMessage `json:"bin"`
	}

	if err := json.Unmarshal(data, &written); err != nil {
		return fmt.Errorf("read a version: %w", err)
	}

	*v = Version{Deprecated: written.Deprecated}

	var script string
	if err := json.Unmarshal(written.Bin, &script); err == nil && script != "" {
		v.Bin = map[string]string{path.Base(written.Name): script}

		return nil
	}

	if err := json.Unmarshal(written.Bin, &v.Bin); err != nil {
		v.Bin = nil
	}

	return nil
}

// Document reads the document of package name from the registry. Its error is
// fetch.ErrNotFound when the registry has no such package.
func (r *Registry) Document(ctx context.Context, name string) (*Document, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	// A scoped name keeps its @ and encodes its /, as npm requests it.
	target := strings.TrimSuffix(r.url(), "/") + "/" +
		strings.Replace(url.PathEscape(name), "%40", "@", 1)

	header := http.Header{"Accept": {full}}

	token := r.Token
	if token == "" && !r.TokenOnly {
		token = os.Getenv("NPM_TOKEN")
	}

	if token != "" {
		header.Set("Authorization", "Bearer "+token)
	}

	body, _, err := fetch.Get(ctx, fetch.RetryClient, target, header, maxDocument)
	if errors.Is(err, fetch.ErrNotFound) {
		return nil, fmt.Errorf("npm registry: no package %s: %w", name, err)
	}

	if err != nil {
		return nil, fmt.Errorf("npm registry: %w", err)
	}

	var doc Document
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, fmt.Errorf("npm registry: %s: %w", name, err)
	}

	if len(doc.Versions) == 0 {
		return nil, errors.New("npm registry: " + name + " has no versions")
	}

	return &doc, nil
}

// url is the registry r reads, resolved as URL documents.
func (r *Registry) url() string {
	return cmp.Or(r.URL, os.Getenv("npm_config_registry"), os.Getenv("NPM_CONFIG_REGISTRY"),
		Default)
}

// Latest returns the version npm install takes, which must provide the
// executable bin unless bin is "": the one the latest dist-tag names, unless it
// is deprecated, as the pin transformer never takes a deprecated version. Then
// it is the highest stable version not deprecated, and with none, the highest
// pre-release.
func (d *Document) Latest(bin string) (string, error) {
	latest, ok := d.candidate()
	if !ok {
		return "", errors.New("no latest version, and no version that is not deprecated")
	}

	if v := d.Versions[latest]; bin != "" && v.Bin[bin] == "" {
		return "", fmt.Errorf("%s provides no executable %s, only %v",
			latest, bin, slices.Sorted(maps.Keys(v.Bin)))
	}

	return latest, nil
}

// candidate returns the version Latest takes, before its executable is checked.
func (d *Document) candidate() (string, bool) {
	tagged := d.DistTags["latest"]
	if v, ok := d.Versions[tagged]; ok && v.Deprecated == "" {
		return tagged, true
	}

	var (
		stable, newest   string
		stableV, newestV *semver.Version
	)

	for _, name := range slices.Sorted(maps.Keys(d.Versions)) {
		sv, err := semver.NewVersion(name)
		if err != nil || d.Versions[name].Deprecated != "" {
			continue
		}

		if newestV == nil || sv.GreaterThan(newestV) {
			newest, newestV = name, sv
		}

		if sv.Prerelease() == "" && (stableV == nil || sv.GreaterThan(stableV)) {
			stable, stableV = name, sv
		}
	}

	if stableV != nil {
		return stable, true
	}

	return newest, newestV != nil
}
