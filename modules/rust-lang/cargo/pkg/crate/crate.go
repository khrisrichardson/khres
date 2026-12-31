// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package crate names a crate of crates.io: its page, its file in the index and
// each version's download. It imports the standard library alone and reads no
// network.
package crate

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// Host is the host of the crate pages a setter names.
const Host = "crates.io"

// Index is the sparse index of crates.io, the one cargo reads.
const Index = "https://index.crates.io"

// Downloads is where crates.io serves each version of a crate, as a .crate file
// that IndexPath's line for the version gives the SHA-256 of.
const Downloads = "https://static.crates.io/crates"

// maxNameLength is the longest crate name crates.io accepts.
const maxNameLength = 64

// NameFromURL returns the crate name in a crates.io crate page URL.
func NameFromURL(rawURL string) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", err
	}

	if !strings.EqualFold(u.Hostname(), Host) {
		return "", fmt.Errorf("%s is not a crate page on %s", rawURL, Host)
	}

	name, ok := strings.CutPrefix(strings.TrimSuffix(u.Path, "/"), "/crates/")
	if !ok || name == "" || strings.Contains(name, "/") {
		return "", errors.New(rawURL + " has no /crates/<name> path")
	}

	return name, nil
}

// ValidName reports whether name is a valid crate name, as crates.io accepts it: ASCII
// letters, digits, - and _, starting with a letter, at most 64 characters.
func ValidName(name string) bool {
	if name == "" || len(name) > maxNameLength {
		return false
	}

	for i, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z':
		case i > 0 && (r >= '0' && r <= '9' || r == '-' || r == '_'):
		default:
			return false
		}
	}

	return true
}

// IndexPath is the path of a crate's file in a sparse index, as cargo computes it
// from the lower-cased name: 1/a, 2/ab, 3/a/abc, and ab/cd/abcd for longer names.
func IndexPath(name string) string {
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

// DownloadURL is the address of the .crate file of version of the crate name.
func DownloadURL(name, version string) string {
	return Downloads + "/" + name + "/" + name + "-" + version + ".crate"
}

// The parts of a registry's download address that cargo fills in.
const (
	markCrate       = "{crate}"
	markVersion     = "{version}"
	markPrefix      = "{prefix}"
	markLowerPrefix = "{lowerprefix}"
	markChecksum    = "{sha256-checksum}"
)

// DownloadFrom is the address of the .crate file of version of the crate name, whose SHA-256
// is sum, in a registry whose config.json has dl as what it is downloaded by, as cargo reads
// that: https://doc.rust-lang.org/cargo/reference/registry-index.html#index-configuration.
func DownloadFrom(dl, name, version, sum string) string {
	filled := strings.NewReplacer(markCrate, name, markVersion, version, markPrefix, prefix(name),
		markLowerPrefix, prefix(strings.ToLower(name)), markChecksum, sum).Replace(dl)
	if filled != dl {
		return filled
	}

	return dl + "/" + name + "/" + version + "/download"
}

// prefix is the directory of a crate's file in an index, with name's own case.
func prefix(name string) string {
	const short = 3

	switch n := len(name); {
	case n < short:
		return strconv.Itoa(n)
	case n == short:
		return "3/" + name[:1]
	default:
		return name[:2] + "/" + name[2:4]
	}
}

// OfCratesIO reports whether address, a URL, is on a host of crates.io.
func OfCratesIO(address string) bool {
	at, err := url.Parse(address)
	if err != nil {
		return false
	}

	host := strings.ToLower(at.Hostname())

	return host == Host || strings.HasSuffix(host, "."+Host)
}

// IsSetter reports whether setter pins the version of a crate: a crate page on
// Host, as NameFromURL reads it, with no ? suffix. A suffixed setter, as
// ?name or a ?semver/ part, pins only part of what the bare one does.
func IsSetter(setter string) bool {
	if strings.Contains(setter, "?") {
		return false
	}

	_, err := NameFromURL(setter)

	return err == nil
}
