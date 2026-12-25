// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package floors raises the pins of any tree past their known vulnerabilities, for the
// module's Floors generator.
package floors

import (
	"context"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/advisories"
)

// Edits returns the edit of each file of source, among those a registered source of
// advisories raises, that pins a version a vulnerability of record affects: the file
// with each such pin raised out of its reach. record is what advisories.Write returns.
// It reads nothing else, so the same tree and record always give the same edits. The
// caller imports the packages that register the sources.
func Edits(ctx context.Context, source tree.Tree, record []byte) (tree.Edits, error) {
	var edits tree.Edits

	read := map[string]bool{}

	for _, pattern := range advisories.Files() {
		files, err := source.Glob(ctx, pattern)
		if err != nil {
			return nil, err
		}

		for _, file := range files {
			if read[file] {
				continue
			}

			read[file] = true

			contents, err := source.Contents(ctx, file)
			if err != nil {
				return nil, err
			}

			raised, err := advisories.Raise(record, file, contents)
			if err != nil {
				return nil, err
			}

			if raised != contents {
				edits = append(edits, tree.Write(file, raised))
			}
		}
	}

	return edits, nil
}
