// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package floors

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/advisories"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
)

// Left is the marked pins of a tree that no source of advisories reads, so nothing says
// whether one has a known vulnerability.
type Left struct {
	// Files are those with marked pins of which none was read, and nothing else to
	// read, in order.
	Files []string
	// Pins are the pins, by file and line.
	Pins []marker.Pin
}

// String says how many pins no source reads, of each kind of package, or is empty when
// there is none.
func (l *Left) String() string {
	if len(l.Pins) == 0 {
		return ""
	}

	kinds := map[string]int{}
	for i := range l.Pins {
		kinds[kind(l.Pins[i].Purl)]++
	}

	counts := make([]string, 0, len(kinds))
	for _, k := range slices.Sorted(maps.Keys(kinds)) {
		counts = append(counts, fmt.Sprintf("%d %s", kinds[k], k))
	}

	return "pins that no source of advisories reads: " + strings.Join(counts, ", ")
}

// Unread returns the marked pins of source that no registered source of advisories reads:
// those of a kind of package that none knows, and those in a file that the one that knows
// theirs does not read.
func Unread(ctx context.Context, source tree.Tree) (*Left, error) {
	marked, err := khrespins.Markers(ctx, source)
	if err != nil {
		return nil, fmt.Errorf("the marked pins: %w", err)
	}

	left := &Left{}

	for len(marked) > 0 {
		file := marked[0].File

		end := slices.IndexFunc(marked, func(p marker.Pin) bool { return p.File != file })
		if end == -1 {
			end = len(marked)
		}

		of := marked[:end]
		marked = marked[end:]

		purls := make([]string, len(of))
		for i := range of {
			purls[i] = of[i].Purl
		}

		judged, otherwise, err := advisories.Judged(file, purls)
		if err != nil {
			return nil, err
		}

		if len(judged) == 0 && !otherwise {
			left.Files = append(left.Files, file)
		}

		for i := range of {
			if !slices.Contains(judged, of[i].Purl) {
				left.Pins = append(left.Pins, of[i])
			}
		}
	}

	return left, nil
}

// kind returns what purl names a package of: its type, with Wolfi's namespace, as
// pkg:apk/wolfi, since an APK is another distribution's too. It says when the package is of
// another registry than the public one of its type, whose advisories are not of it.
func kind(purl string) string {
	parts := strings.SplitN(purl, "/", 3)

	of := parts[0]
	if of == "pkg:apk" && len(parts) == 3 {
		of += "/" + parts[1]
	}

	if _, elsewhere := marker.OtherRegistry(purl); elsewhere {
		of += " of another registry"
	}

	return of
}
