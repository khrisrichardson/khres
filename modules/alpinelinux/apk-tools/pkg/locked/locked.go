// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package locked reads the files of a package an apko lock file holds, with no
// apk and nothing installed, so a program can take a tool out of the package a
// module installs it from.
//
// A lock names each package by its URL and checksum. Open refuses one whose
// bytes are not those the lock names, by the checks apk makes: the lock's
// checksum is of the package's control section, which holds the checksum of its
// data. The files are read from the bytes that were checked.
//
// It rests on golang/go/pkg/fetch.
package locked

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"strings"

	"chainguard.dev/apko/pkg/apk/expandapk"
	"chainguard.dev/apko/pkg/lock"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/fetch"
)

// limit bounds a package as it is downloaded, compressed. The largest a tool
// here is installed from is under 100 MB.
const limit = 1 << 30

// checksumPrefix starts the checksum of a package in a lock: apk's name for a
// SHA-1, in base64.
const checksumPrefix = "Q1"

// Package is the files of a package. Its paths have no leading slash, as those
// of any fs.FS.
type Package struct {
	fs.FS

	// Version is the package's version, as the lock names it.
	Version string

	expanded *expandapk.APKExpanded
}

// Close releases what p's files are read from.
func (p *Package) Close() error {
	return errors.Join(p.expanded.TarFS.Close(), p.expanded.Close())
}

// Open returns the package name for architecture, as apk names one, such as
// x86_64, that contents, an apko lock file, holds. It downloads the package
// with client, or fetch.RetryClient when nil. It fails when the lock holds no
// such package, and when the package is not the one the lock names.
func Open(
	ctx context.Context, client *http.Client, contents, name, architecture string,
) (*Package, error) {
	held, err := find(contents, name, architecture)
	if err != nil {
		return nil, err
	}

	body, _, err := fetch.Get(ctx, client, held.URL, nil, limit)
	if err != nil {
		return nil, fmt.Errorf("download the package %s: %w", name, err)
	}

	expanded, err := expandapk.ExpandApk(ctx, bytes.NewReader(body), "")
	if err != nil {
		return nil, fmt.Errorf("read the package %s: %w", name, err)
	}

	p := &Package{FS: expanded.TarFS, Version: held.Version, expanded: expanded}

	if err := matches(expanded, held.Checksum); err != nil {
		return nil, errors.Join(
			fmt.Errorf("the package at %s is not the one the lock names: %w", held.URL, err),
			p.Close())
	}

	return p, nil
}

// find returns the package name for architecture that contents, a lock, holds.
func find(contents, name, architecture string) (*lock.LockPkg, error) {
	var held lock.Lock
	if err := json.Unmarshal([]byte(contents), &held); err != nil {
		return nil, fmt.Errorf("parse the lock: %w", err)
	}

	for i := range held.Contents.Packages {
		p := &held.Contents.Packages[i]
		if p.Name == name && p.Architecture == architecture {
			return p, nil
		}
	}

	return nil, fmt.Errorf("the lock holds no package %s for %s", name, architecture)
}

// matches fails unless checksum is that of p's control section, and the
// checksum the control section holds is that of its data.
func matches(p *expandapk.APKExpanded, checksum string) error {
	encoded, ok := strings.CutPrefix(checksum, checksumPrefix)
	if !ok {
		return fmt.Errorf("the lock's checksum is %q, want one that starts with %s",
			checksum, checksumPrefix)
	}

	control, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return fmt.Errorf("read the lock's checksum: %w", err)
	}

	if !bytes.Equal(control, p.ControlHash) {
		return fmt.Errorf("its control section has the checksum %s%s, want %s", checksumPrefix,
			base64.StdEncoding.EncodeToString(p.ControlHash), checksum)
	}

	info, err := p.PkgInfo()
	if err != nil {
		return fmt.Errorf("read its control section: %w", err)
	}

	if got := hex.EncodeToString(p.PackageHash); got != info.DataHash {
		return fmt.Errorf("its files have the checksum %s, want %q", got, info.DataHash)
	}

	return nil
}
