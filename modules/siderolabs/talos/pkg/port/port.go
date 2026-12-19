// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package port reads the marks of the Go files that port Talos code.
//
// A port's mark names the Talos release it was last compared with, and the
// Talos files it ports, one to a line below it:
//
//	//talos:ports github.com/siderolabs/talos@v1.14.7
//	// internal/pkg/containers/image/verify/verify.go
//
// The release is a review's record: it moves when someone has compared the
// port with what those files hold at a newer release.
package port

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"dagger.io/dagger/core"
)

// Marker opens a port's mark, before @ and the release.
const Marker = "//talos:ports github.com/siderolabs/talos"

// A Port is a Go file of the workspace that ports Talos code.
type Port struct {
	// File is the Go file, from the workspace root.
	File string
	// Reviewed is the Talos release the port was last compared with, such as
	// v1.14.7.
	Reviewed string
	// Sources are the Talos files it ports, from the repository root.
	Sources []string
}

// Parse returns the port the Go source code of file marks, and false when no
// line of it is a mark. A mark without a release, or without a file below it,
// is an error, as is a second mark. A release or a file is one word: a space
// of any kind, such as a carriage return within the line, ends the listing,
// and in the release is an error.
func Parse(file, code string) (Port, bool, error) {
	p := Port{File: file}
	found, listing := false, false

	for line := range strings.Lines(code) {
		line = strings.TrimRight(line, "\r\n")
		if rest, ok := strings.CutPrefix(line, Marker); ok {
			if found {
				return Port{}, false, fmt.Errorf("%s: a second %s", file, Marker)
			}

			release, ok := strings.CutPrefix(rest, "@")
			if !ok || release == "" || strings.ContainsFunc(release, unicode.IsSpace) {
				return Port{}, false, fmt.Errorf("%s: %s names no release, as %s@v1.14.7",
					file, Marker, Marker)
			}

			p.Reviewed, found, listing = release, true, true

			continue
		}

		if !listing {
			continue
		}

		source, ok := strings.CutPrefix(line, "// ")
		if !ok || source == "" || strings.ContainsFunc(source, unicode.IsSpace) {
			listing = false

			continue
		}

		p.Sources = append(p.Sources, source)
	}

	if found && len(p.Sources) == 0 {
		return Port{}, false, fmt.Errorf("%s: %s lists no Talos file below it", file, Marker)
	}

	return p, found, nil
}

// Find returns the ports among the Go files of src, by file, as Parse reads
// them. Generated files should be left out of src: they port nothing.
func Find(ctx context.Context, src *core.Directory) ([]Port, error) {
	hits, err := src.Search(ctx, "^"+Marker, core.DirectorySearchOpts{Globs: []string{"**/*.go"}})
	if err != nil {
		return nil, fmt.Errorf("find ports of Talos code: %w", err)
	}

	var files []string

	for i := range hits {
		file, err := hits[i].FilePath(ctx)
		if err != nil {
			return nil, err
		}

		files = append(files, file)
	}

	slices.Sort(files)

	var ports []Port

	for _, file := range slices.Compact(files) {
		code, err := src.File(file).Contents(ctx)
		if err != nil {
			return nil, err
		}

		p, ok, err := Parse(file, code)
		if err != nil {
			return nil, err
		}

		if ok {
			ports = append(ports, p)
		}
	}

	return ports, nil
}
