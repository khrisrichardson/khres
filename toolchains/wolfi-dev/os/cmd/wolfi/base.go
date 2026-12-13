// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"chainguard.dev/apko/pkg/apk/apk"
	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/workspace"

	"dagger/wolfi/internal/dagger"
)

// BaseChanges returns what moved in wolfi-base's packages from the image that
// from, an env.yaml as this module's once was, pins to the one it pins now: a
// line per package added, removed or at another version, by name, such as
// "glibc 2.42-r3 → 2.42-r4". Wolfi is rolling, so a moved digest names no
// release; this is its changelog. It is empty when no package moved.
func (*Wolfi) BaseChanges(
	ctx context.Context,
	// env.yaml as it was, such as before an upgrade.
	from *dagger.File,
) (string, error) {
	old, err := from.Contents(ctx)
	if err != nil {
		return "", err
	}

	was, err := workspace.Pinned([]byte(old), baseSetter)
	if err != nil {
		return "", fmt.Errorf("from: %w", err)
	}

	is, err := workspace.Pinned(envFile, baseSetter)
	if err != nil {
		return "", err
	}

	before, err := baseVersions(ctx, was)
	if err != nil {
		return "", err
	}

	after, err := baseVersions(ctx, is)
	if err != nil {
		return "", err
	}

	return moved(before, after), nil
}

// baseVersions returns the version of each package the wolfi-base image pinned
// as ref, a tag and digest, installs, by name, from apk's installed database.
func baseVersions(ctx context.Context, ref string) (map[string]string, error) {
	db, err := core.NewContainer().From(baseSetter + ":" + ref).File(installedDB).Contents(ctx)
	if err != nil {
		return nil, err
	}

	installed, err := apk.ParseInstalled(strings.NewReader(db))
	if err != nil {
		return nil, fmt.Errorf("parse %s of %s: %w", installedDB, ref, err)
	}

	out := make(map[string]string, len(installed))
	for _, p := range installed {
		out[p.Name] = p.Version
	}

	return out, nil
}

// moved returns a line, by name, for each package whose version differs from
// before to after, or that only one holds.
func moved(before, after map[string]string) string {
	names := slices.Sorted(maps.Keys(before))
	for name := range after {
		if _, ok := before[name]; !ok {
			names = append(names, name)
		}
	}

	slices.Sort(names)

	var b strings.Builder

	for _, name := range names {
		was, wasOK := before[name]

		is, isOK := after[name]
		switch {
		case !wasOK:
			fmt.Fprintf(&b, "%s added at %s\n", name, is)
		case !isOK:
			fmt.Fprintf(&b, "%s removed, was %s\n", name, was)
		case was != is:
			fmt.Fprintf(&b, "%s %s → %s\n", name, was, is)
		}
	}

	return b.String()
}
