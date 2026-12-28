// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/fetch"
	"github.com/khrisrichardson/khres/modules/google/osv.dev/pkg/osv"

	"dagger/npm/internal/dagger"
)

// overridesFile is the file Overrides writes, which a tool module keeps beside
// its pins.
const overridesFile = "overrides.json"

// osvTimeout bounds each request to osv.dev, with every time it is sent again.
const osvTimeout = time.Minute

// Overrides returns an overrides.json for the npm packages envFile, a tool
// module's pinned.go or env.yaml, pins: for each version of a package in the lock npm
// resolves for them, without overrides, that a known vulnerability affects, the
// smallest version osv.dev knows fixes it, keyed by the vulnerable version, as
// in {"katex@0.16.47": "0.18.2"}. Package writes it into package.json's
// overrides, which replace only that version, wherever the lock has it.
//
// Its answer follows osv.dev rather than envFile, so a tool module's generator
// that writes it runs only when asked to, as the weekly update does. For the
// same reason it runs once a session.
// +cache="session"
func (m *Npm) Overrides(
	ctx context.Context,
	// The tool module's pinned.go, whose pins' purls name the packages, as
	// pkg:npm/<name>, or an env.yaml, whose ${https://www.npmjs.com/package/<name>}
	// setters do.
	envFile *dagger.File,
) (*dagger.File, error) {
	dir, err := m.Package(ctx, envFile, nil, nil)
	if err != nil {
		return nil, err
	}

	lock, err := dir.File("package-lock.json").Contents(ctx)
	if err != nil {
		return nil, fmt.Errorf("read package-lock.json: %w", err)
	}

	pkgs, err := lockPackages([]byte(lock))
	if err != nil {
		return nil, err
	}

	fixes, err := osv.Fixes(ctx, &http.Client{
		Transport: fetch.RetryClient.Transport, Timeout: osvTimeout,
	}, pkgs)
	if err != nil {
		return nil, err
	}

	data, err := json.MarshalIndent(overridesOf(fixes), "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode the overrides: %w", err)
	}

	return core.NewDirectory().WithNewFile(overridesFile, string(data)+"\n").File(overridesFile), nil
}

// lockVersions are the lockfile versions of a package-lock.json that lockPackages
// reads: those with a packages section, which npm 7 and later write.
var lockVersions = []int{2, 3}

// lockPackages returns each package version lock, a package-lock.json, installs,
// once each, in name and version order: the root package and links to local
// directories are not installed from the registry, and are left out. A lock of a
// version not in lockVersions is an error, since reading no package there would
// read as none to override.
func lockPackages(lock []byte) ([]osv.Package, error) {
	var l struct {
		LockfileVersion int `json:"lockfileVersion"`

		Packages map[string]struct {
			Name    string `json:"name"`
			Version string `json:"version"`
			Link    bool   `json:"link"`
		} `json:"packages"`
	}
	if err := json.Unmarshal(lock, &l); err != nil {
		return nil, fmt.Errorf("parse package-lock.json: %w", err)
	}

	if !slices.Contains(lockVersions, l.LockfileVersion) {
		return nil, fmt.Errorf("package-lock.json is of lockfile version %d, and only %v are known, "+
			"which npm 7 and later write", l.LockfileVersion, lockVersions)
	}

	seen := map[osv.Package]bool{}

	for key, p := range l.Packages {
		if key == "" || p.Link || p.Version == "" {
			continue
		}
		// A key is the path the package installs at, such as
		// node_modules/a/node_modules/b; an aliased package records its
		// real name.
		name := p.Name
		if name == "" {
			_, name, _ = cutLast(key, "node_modules/")
		}

		seen[osv.Package{Ecosystem: osv.Npm, Name: name, Version: p.Version}] = true
	}

	return slices.SortedFunc(maps.Keys(seen), func(a, b osv.Package) int {
		return strings.Compare(a.Name+"@"+a.Version, b.Name+"@"+b.Version)
	}), nil
}

// cutLast slices s around the last instance of sep, as strings.Cut does around
// the first.
func cutLast(s, sep string) (before, after string, found bool) {
	if before, after, ok := strings.CutLast(s, sep); ok {
		return before, after, true
	}

	return s, "", false
}

// overridesOf returns fixes as npm overrides: each vulnerable version, as
// name@version, to the version that fixes it.
func overridesOf(fixes map[osv.Package]string) map[string]string {
	out := make(map[string]string, len(fixes))
	for p, fix := range fixes {
		out[p.Name+"@"+p.Version] = fix
	}

	return out
}

// readOverrides returns the overrides of file, an overrides.json.
func readOverrides(ctx context.Context, file *dagger.File) (map[string]string, error) {
	contents, err := file.Contents(ctx)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", overridesFile, err)
	}

	return parseOverrides([]byte(contents))
}

// parseOverrides returns the overrides of overrides.json's contents, failing on
// a key that names no version, which would replace every version of a package.
func parseOverrides(contents []byte) (map[string]string, error) {
	var out map[string]string
	if err := json.Unmarshal(contents, &out); err != nil {
		return nil, fmt.Errorf("parse overrides.json: %w", err)
	}

	for key, version := range out {
		// A scoped name begins with @, so the version follows a later one.
		i := strings.LastIndex(key, "@")
		if i <= 0 || strings.TrimSpace(key[i+1:]) == "" || strings.TrimSpace(version) == "" {
			return nil, fmt.Errorf("overrides.json: %q: want name@version to a version", key)
		}
	}

	return out, nil
}
