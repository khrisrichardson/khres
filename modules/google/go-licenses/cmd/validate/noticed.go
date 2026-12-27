// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/licenseclassifier/v2/assets"

	golicenses "dagger/go-licenses-validate/internal/dagger/clients/go-licenses"
)

// The kinds of text go-licenses' classifier tells apart that name a license: its full
// text, and the notice that a file is under it. go-licenses takes only the first.
const (
	fullText = "License"
	notice   = "Header"
)

// readLicense prints the license file at the root of the module its argument names, or
// nothing when it has none. Each command unpacks the modules anew, so it asks for the
// module first.
const readLicense = `set -e
go mod download "$1"
dir=$(go list -m -f '{{.Dir}}' "$1")
for file in "$dir"/LICEN[CS]E*; do
	if [ -f "$file" ]; then cat "$file"; fi
done`

// noticed returns found with each library go-licenses found no license for under the
// licenses the license file of its module, one of dependencies, gives notice of.
func noticed(
	ctx context.Context, checker *golicenses.GoLicenses, found []library, dependencies []string,
) ([]library, error) {
	var out []library

	names := map[string][]string{}

	for _, l := range found {
		module := moduleOf(l.name, dependencies)
		if l.license != "" || module == "" {
			out = append(out, l)

			continue
		}

		if _, read := names[module]; !read {
			text, err := checker.Ctr().
				WithExec([]string{"sh", "-c", readLicense, "sh", module}).Stdout(ctx)
			if err != nil {
				return nil, fmt.Errorf("read the license of %s: %w", module, err)
			}

			if names[module], err = licensesOf(text); err != nil {
				return nil, err
			}
		}

		if len(names[module]) == 0 {
			out = append(out, l)
		}

		for _, name := range names[module] {
			out = append(out, library{name: l.name, license: name})
		}
	}

	return out, nil
}

// licensesOf returns the licenses text holds, or gives notice of, each once, as
// go-licenses' own classifier names them.
func licensesOf(text string) ([]string, error) {
	classifier, err := assets.DefaultClassifier()
	if err != nil {
		return nil, fmt.Errorf("load the license classifier: %w", err)
	}

	matched, err := classifier.MatchFrom(strings.NewReader(text))
	if err != nil {
		return nil, fmt.Errorf("classify a license: %w", err)
	}

	var names []string

	seen := map[string]bool{}

	for _, m := range matched.Matches {
		if (m.MatchType == fullText || m.MatchType == notice) && !seen[m.Name] {
			seen[m.Name] = true
			names = append(names, m.Name)
		}
	}

	return names, nil
}
