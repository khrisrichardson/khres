// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package pins

import (
	"errors"
	"fmt"
	"net/url"
	"path"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/sources"
)

// assetSuffix extends a release asset's setter to the setter of the asset's
// name, as the cli/cli transformer writes it: the same source.
const assetSuffix = "?asset"

// Source is where a setter's value comes from: the source, by its purl
// without a version, and the policy the setter follows there, empty for the
// source's default.
type Source struct {
	Purl   string
	Policy string
}

// SourceOf returns the source setter names. A setter that extends another to
// pin part of the same value, as a commit's ?ref/hash/string or an asset's
// ?asset does, names the same source. A qualifier that is a bare word, as in
// https://github.com/siderolabs/talos.git?next, names a policy: the second
// Transformer for that source, named by the setter. It fails for a setter that
// names no source, as a file of the workspace's does.
func SourceOf(setter string) (Source, error) {
	if !NamesSource(setter) {
		return Source{}, fmt.Errorf("${%s} names no source", setter)
	}

	bare := strings.TrimSuffix(strings.TrimSuffix(setter, commitSuffix), assetSuffix)

	if !scheme.MatchString(bare) {
		return Source{Purl: sources.Image(imageRepository(bare))}, nil
	}

	u, err := url.Parse(bare)
	if err != nil {
		return Source{}, fmt.Errorf("${%s}: %w", setter, err)
	}

	var policy string
	if u.RawQuery != "" && !strings.ContainsAny(u.RawQuery, "=&/") {
		policy, u.RawQuery = u.RawQuery, ""
	}

	purl, err := sourceOfURL(u)
	if err != nil {
		return Source{}, fmt.Errorf("${%s}: %w", setter, err)
	}

	return Source{Purl: purl, Policy: policy}, nil
}

// Purl returns the purl that marks a pin setter writes, as marker reads it: its
// source's, and for a file of a GitHub release the file's name too, since a
// release's files differ in content. It is as readable as purl allows, with
// escapes only where the purl would not read the same without them. It is
// empty for an asset's ?asset, which is the file's name and not a pin.
func Purl(setter string) (string, error) {
	if _, ok := NamesFile(setter); ok {
		return "", nil
	}

	source, err := SourceOf(setter)
	if err != nil {
		return "", err
	}

	purl := source.Purl
	if strings.HasPrefix(purl, "pkg:github/") && strings.Contains(setter, "/releases/") {
		purl += "?file_name=" + path.Base(setter)
	}

	canonical, err := marker.Canonical(purl)
	if err != nil {
		return "", fmt.Errorf("${%s}: %w", setter, err)
	}

	readable, err := url.PathUnescape(canonical)
	if err != nil {
		return canonical, nil //nolint:nilerr // the escaped form is as right
	}

	if again, err := marker.Canonical(readable); err != nil || again != canonical ||
		strings.ContainsAny(readable, " \t") {
		return canonical, nil //nolint:nilerr // the readable form is another purl
	}

	return readable, nil
}

// NamesFile returns the setter that pins a file of a release, given the one that
// writes only that file's name, its ?asset, and false for any other setter.
func NamesFile(setter string) (string, bool) {
	return strings.CutSuffix(setter, assetSuffix)
}

// imageRepository returns the repository of the image ref names, which has no
// scheme and names its registry's host first: ref without a tag or digest,
// which are versions of it, as docker.io/alpine for docker.io/alpine:3.
func imageRepository(ref string) string {
	// A ? starts the part of the image a setter writes, as ?name:tag@digest.
	ref, _, _ = strings.Cut(ref, "?")
	ref, _, _ = strings.Cut(ref, "@")

	slash := strings.LastIndex(ref, "/")
	if colon := strings.LastIndex(ref, ":"); colon > slash {
		ref = ref[:colon]
	}

	return ref
}

// sourceOfURL returns the purl of the source at u, by the host that serves it:
// a Wolfi package, a GitHub repository's tags or releases, an npm package, a
// crate, or, from any other host, the file u downloads.
func sourceOfURL(u *url.URL) (string, error) {
	segments := strings.Split(strings.Trim(u.Path, "/"), "/")

	switch u.Host {
	case "packages.wolfi.dev":
		return wolfiSource(u)
	case "github.com":
		repository := len(segments) == 2 && strings.HasSuffix(segments[1], ".git")
		release := len(segments) > 3 && segments[2] == "releases"

		if !repository && !release {
			return "", errors.New("want a repository's .git or a release's download")
		}

		return sources.GitHub(segments[0], strings.TrimSuffix(segments[1], ".git")), nil
	case "www.npmjs.com":
		name, ok := strings.CutPrefix(u.Path, "/package/")
		if !ok || name == "" {
			return "", errors.New("want https://www.npmjs.com/package/<name>")
		}

		return sources.Npm(name), nil
	case "crates.io":
		if len(segments) != 2 || segments[0] != "crates" {
			return "", errors.New("want https://crates.io/crates/<name>")
		}

		return sources.Cargo(segments[1]), nil
	default:
		return sources.Download(u.String()), nil
	}
}

// wolfiSource returns the purl of the Wolfi package at u.
func wolfiSource(u *url.URL) (string, error) {
	// A + is itself, as in libstdc++, not a space as in a form's query.
	query, err := url.ParseQuery(strings.ReplaceAll(u.RawQuery, "+", "%2B"))
	if err != nil {
		return "", err
	}

	name := query.Get("name")
	if u.Path != "/os" || name == "" {
		return "", errors.New("want https://packages.wolfi.dev/os?name=<package>")
	}

	return sources.Wolfi(name), nil
}
