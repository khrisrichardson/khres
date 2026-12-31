// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package lock reads which crates the Cargo.lock published in a crate locks, each at the one
// version that cargo install --locked builds the crate with.
//
// It downloads the crate from crates.io and checks it against the index. A published version
// never changes, so what it locks is known once and for all. It is a Go package, not a Dagger
// module, so whoever asks a database about those crates and whoever judges them by its answer
// read a lock the same way.
package lock

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"

	"github.com/pelletier/go-toml/v2"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/fetch"
	"github.com/khrisrichardson/khres/modules/rust-lang/cargo/pkg/crate"
)

// ErrNone is why nothing is known of what a crate locks: it publishes no Cargo.lock, so
// cargo install --locked locks nothing either.
var ErrNone = errors.New(
	"the crate publishes no Cargo.lock, so cargo install --locked locks nothing")

// Package is a version of a crate that a lock locks.
type Package struct {
	Name, Version string
}

// limit bounds a .crate file, what is read of it and a crate's index file.
const limit = 64 << 20

// registry is the source a Cargo.lock gives a crate of crates.io, and sparse the one it gives
// it from the index that cargo reads today.
const (
	registry = "registry+https://github.com/rust-lang/crates.io-index"
	sparse   = "sparse+" + crate.Index + "/"
)

// versions are the versions of a Cargo.lock that Packages reads. Cargo writes none in one of
// version 1 or 2, which reads as 0.
var versions = []int{0, 3, 4}

// Published returns the crates of crates.io that the Cargo.lock published in version of the
// crate name locks, as Packages does, reading the .crate file with client and checking it
// against the index. Its error is ErrNone when the crate publishes none.
func Published(ctx context.Context, client *http.Client, name, version string) ([]Package, error) {
	return read(ctx, client, crate.Index, name, version, func(string) (string, error) {
		return crate.DownloadURL(name, version), nil
	})
}

// PublishedIn does what Published does for a crate of the registry whose sparse index is at
// index, a mirror of crates.io, and asks crates.io nothing: it fails when the config.json of
// the index has crates downloaded from there.
func PublishedIn(
	ctx context.Context, client *http.Client, index, name, version string,
) ([]Package, error) {
	return read(ctx, client, index, name, version, func(sum string) (string, error) {
		body, _, err := fetch.Get(ctx, client, index+"/config.json", nil, limit)
		if err != nil {
			return "", fmt.Errorf("read where the index has crates downloaded from: %w", err)
		}

		var config struct {
			Download string `json:"dl"`
		}
		if err := json.Unmarshal(body, &config); err != nil {
			return "", fmt.Errorf("parse %s/config.json: %w", index, err)
		}

		switch {
		case config.Download == "":
			return "", fmt.Errorf("%s/config.json has no dl, which says where crates are "+
				"downloaded from", index)
		case crate.OfCratesIO(config.Download):
			return "", fmt.Errorf("%s/config.json has crates downloaded from crates.io itself, "+
				"which is not asked when another registry is named in its place", index)
		}

		return crate.DownloadFrom(config.Download, name, version, sum), nil
	})
}

// read returns what Published does, of a crate whose index is at from and whose .crate
// file is at what address returns for its checksum.
func read(
	ctx context.Context, client *http.Client, from, name, version string,
	address func(sum string) (string, error),
) ([]Package, error) {
	index, _, err := fetch.Get(ctx, client, from+"/"+crate.IndexPath(name), nil, limit)
	if err != nil {
		return nil, fmt.Errorf("read the index: %w", err)
	}

	sum, err := checksum(index, version)
	if err != nil {
		return nil, err
	}

	at, err := address(sum)
	if err != nil {
		return nil, err
	}

	file, _, err := fetch.Get(ctx, client, at, nil, limit)
	if err != nil {
		return nil, fmt.Errorf("download the crate: %w", err)
	}

	if got := sha256.Sum256(file); hex.EncodeToString(got[:]) != sum {
		return nil, fmt.Errorf("the .crate file's SHA-256 is %x, not the index's %s", got, sum)
	}

	contents, err := lockIn(file, name+"-"+version+"/Cargo.lock")
	if err != nil {
		return nil, err
	}

	return Packages(contents)
}

// checksum returns the SHA-256 of version's .crate file, from its line in index, a crate's
// file in the sparse index.
func checksum(index []byte, version string) (string, error) {
	sc := bufio.NewScanner(bytes.NewReader(index))
	sc.Buffer(nil, len(index)+1)

	for sc.Scan() {
		var line struct {
			Version  string `json:"vers"`
			Checksum string `json:"cksum"`
		}
		if err := json.Unmarshal(sc.Bytes(), &line); err != nil {
			return "", fmt.Errorf("index: %w", err)
		}

		if line.Version == version {
			return line.Checksum, nil
		}
	}

	if err := sc.Err(); err != nil {
		return "", fmt.Errorf("read the index: %w", err)
	}

	return "", fmt.Errorf("the index has no version %s", version)
}

// lockIn returns the file at path in file, a gzipped tar archive, or ErrNone.
func lockIn(file []byte, path string) ([]byte, error) {
	gz, err := gzip.NewReader(bytes.NewReader(file))
	if err != nil {
		return nil, fmt.Errorf("open the crate: %w", err)
	}

	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil, ErrNone
		}

		if err != nil {
			return nil, fmt.Errorf("read the crate: %w", err)
		}

		if h.Name == path {
			contents, err := io.ReadAll(io.LimitReader(tr, limit))
			if err != nil {
				return nil, fmt.Errorf("read %s: %w", path, err)
			}

			return contents, nil
		}
	}
}

// Packages returns the crates of crates.io that contents, a Cargo.lock, locks, leaving out
// the crate itself and any from another source, such as Git. One of a version that it does
// not know is an error, since what it reads there may not be all that the crate locks.
func Packages(contents []byte) ([]Package, error) {
	var file struct {
		Version int `toml:"version"`
		Package []struct {
			Name    string `toml:"name"`
			Version string `toml:"version"`
			Source  string `toml:"source"`
		} `toml:"package"`
	}
	if err := toml.Unmarshal(contents, &file); err != nil {
		return nil, fmt.Errorf("the crate's Cargo.lock: %w", err)
	}

	if !slices.Contains(versions, file.Version) {
		return nil, fmt.Errorf("the crate's Cargo.lock is of version %d, and only 1 to 4 are known",
			file.Version)
	}

	var out []Package

	for _, p := range file.Package {
		if p.Source == registry || p.Source == sparse {
			out = append(out, Package{Name: p.Name, Version: p.Version})
		}
	}

	return out, nil
}
