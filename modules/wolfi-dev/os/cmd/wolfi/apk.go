// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"archive/tar"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"chainguard.dev/apko/pkg/apk/apk"

	"dagger/wolfi/internal/dagger"
)

// apkBinary is Wolfi's package manager.
const apkBinary = "apk"

// Apk is a Wolfi package as the pinned image installs it.
type Apk struct {
	// The package's name, such as cosign-3.
	Name string
	// The version installed, as apk lists it, such as 3.0.2-r1, or empty when
	// Wolfi has no package of that name, as when only another package provides
	// it, as cosign-3 provides cosign.
	Version string
	// The paths of the files the package installs, from the root, such as
	// /usr/bin/cosign.
	Files []string

	// +private
	Ctr *dagger.Container
}

// installedDB is apk's database of the packages installed in an image.
const installedDB = "/lib/apk/db/installed"

// Apk installs Wolfi's current package name in the pinned image and returns
// it, with no version when Wolfi has no such package, or when apk installs
// another package that provides the name. It reads apk's installed
// database with apko's parser, so it runs nothing in the image to list it.
func (m *Wolfi) Apk(ctx context.Context, name string) (*Apk, error) {
	ctr, err := m.Container(ctx, []string{name}, nil)
	if err != nil {
		return nil, err
	}

	db, err := ctr.File(installedDB).Contents(ctx)

	var execErr *dagger.ExecError
	if errors.As(err, &execErr) && noSuchPackage(execErr.Stderr, name) {
		return &Apk{Name: name}, nil
	}

	if err != nil {
		return nil, err
	}

	return parseApk(name, db, ctr)
}

// noSuchPackage reports whether stderr, what apk add wrote, says Wolfi has no
// package named name, as apk lists each such package on a line of its own:
//
//	ERROR: unable to select packages:
//	  name (no such package):
//	    required by: world[name]
//
// Any other failure, such as a network error or a conflict, is not one.
func noSuchPackage(stderr, name string) bool {
	for line := range strings.Lines(stderr) {
		if strings.TrimSpace(line) == name+" (no such package):" {
			return true
		}
	}

	return false
}

// parseApk returns the package name as db, apk's installed database,
// describes it, installed in ctr, with no version when db lists no package of
// that name: apk installed another that provides it.
func parseApk(name, db string, ctr *dagger.Container) (*Apk, error) {
	installed, err := apk.ParseInstalled(strings.NewReader(db))
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", installedDB, err)
	}

	i := slices.IndexFunc(installed, func(p *apk.InstalledPackage) bool { return p.Name == name })
	if i < 0 {
		return &Apk{Name: name}, nil
	}

	a := &Apk{Name: name, Version: installed[i].Version, Ctr: ctr}
	for j := range installed[i].Files {
		if f := &installed[i].Files[j]; f.Typeflag != tar.TypeDir {
			a.Files = append(a.Files, "/"+f.Name)
		}
	}

	return a, nil
}

// File returns the file the package installs at path.
func (a *Apk) File(path string) *dagger.File {
	return a.Ctr.File(path)
}
