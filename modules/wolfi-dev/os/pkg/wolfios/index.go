// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package wolfios

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/fetch"
)

// indexes are the addresses of Wolfi's index of each architecture it builds for.
var indexes = []string{
	"https://packages.wolfi.dev/os/x86_64/APKINDEX.tar.gz",
	"https://packages.wolfi.dev/os/aarch64/APKINDEX.tar.gz",
}

// indexLimit bounds an index as Wolfi sends it, 10 MB in December 2026, and unpackedLimit
// bounds what it unpacks to.
const (
	indexLimit    = 128 << 20
	unpackedLimit = 2 << 30
)

// unpublished returns, by package and version, each version of listed that is above one of
// pinned and that Wolfi's index lacks for some architecture, with the source listed gives for
// it. It reads the indexes through client, and only when a listed version is above a pin.
func unpublished(
	ctx context.Context, client *http.Client,
	pinned map[string][]string, listed map[string]map[string]string,
) (map[string]map[string]Unpublished, error) {
	above, err := abovePins(pinned, listed)
	if err != nil || len(above) == 0 {
		return nil, err
	}

	var has map[string][]string

	for _, address := range indexes {
		in, err := indexed(ctx, client, address, above)
		if err != nil {
			return nil, err
		}

		if has == nil {
			has = in

			continue
		}

		for name := range has {
			has[name] = slices.DeleteFunc(has[name], func(v string) bool {
				return !slices.Contains(in[name], v)
			})
		}
	}

	out := map[string]map[string]Unpublished{}

	for name, fixes := range above {
		for _, fix := range fixes {
			next, err := atOrAbove(fix, has[name])
			if err != nil {
				return nil, fmt.Errorf("%s: %w", name, err)
			}

			if next == fix {
				continue
			}

			if out[name] == nil {
				out[name] = map[string]Unpublished{}
			}

			out[name][fix] = Unpublished{Next: next, Source: listed[name][fix]}
		}
	}

	return out, nil
}

// abovePins returns, by package, the versions of listed that are above one of pinned.
func abovePins(
	pinned map[string][]string, listed map[string]map[string]string,
) (map[string][]string, error) {
	above := map[string][]string{}

	for name, fixes := range listed {
		for _, fix := range slices.Sorted(maps.Keys(fixes)) {
			for _, pin := range pinned[name] {
				order, err := CompareVersions(fix, pin)
				if err != nil {
					return nil, fmt.Errorf("%s: %w", name, err)
				}

				if order > 0 {
					above[name] = append(above[name], fix)

					break
				}
			}
		}
	}

	return above, nil
}

// atOrAbove returns the smallest of versions that is at or above fix, or "" when none is.
func atOrAbove(fix string, versions []string) (string, error) {
	least := ""

	for _, v := range versions {
		order, err := CompareVersions(v, fix)
		if err != nil {
			return "", err
		}

		if order < 0 {
			continue
		}

		if least != "" {
			if order, err = CompareVersions(v, least); err != nil {
				return "", err
			}
		}

		if least == "" || order < 0 {
			least = v
		}
	}

	return least, nil
}

// indexed returns the versions of each package of names that the index at address has, read
// through client.
func indexed(
	ctx context.Context, client *http.Client, address string, names map[string][]string,
) (map[string][]string, error) {
	body, _, err := fetch.Get(ctx, client, address, nil, indexLimit)
	if err != nil {
		return nil, err
	}

	unzipped, err := gzip.NewReader(bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("unpack %s: %w", address, err)
	}

	files := tar.NewReader(io.LimitReader(unzipped, unpackedLimit))

	for {
		header, err := files.Next()
		if err != nil {
			return nil, fmt.Errorf("find the index in %s: %w", address, err)
		}

		if header.Name != "APKINDEX" {
			continue
		}

		versions, err := indexVersions(files, names)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", address, err)
		}

		return versions, nil
	}
}

// indexVersions returns the versions of each package of names that index, an APKINDEX, has:
// a paragraph for each version of a package, with its name after P: and its version after V:.
func indexVersions(index io.Reader, names map[string][]string) (map[string][]string, error) {
	out := map[string][]string{}
	lines := bufio.NewReader(index)
	name, version, seen := "", "", false

	for {
		line, err := lines.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("read the index: %w", err)
		}

		line = strings.TrimSuffix(line, "\n")

		if of, ok := strings.CutPrefix(line, "P:"); ok {
			name, seen = of, true
		} else if at, ok := strings.CutPrefix(line, "V:"); ok {
			version = at
		}

		if line == "" {
			if _, ok := names[name]; ok && version != "" {
				out[name] = append(out[name], version)
			}

			name, version = "", ""
		}

		if err != nil {
			break
		}
	}

	if !seen {
		return nil, errors.New("the index has no package")
	}

	return out, nil
}
