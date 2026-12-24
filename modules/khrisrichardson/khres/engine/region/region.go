// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package region finds the named regions of a Markdown file, which a generator
// claims with the declaration package's Regions, and writes other text in them:
// each lies between the HTML comments <!-- BEGIN name --> and <!-- END name -->.
// A generator fills a table where its reader is, and leaves the rest of the
// file as written.
//
// It rests on nothing but Go's library.
package region

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// begin matches the line that opens a region, capturing its name.
var begin = regexp.MustCompile(`(?m)^<!-- BEGIN (\S+) -->$`)

// Names returns the names of the regions of contents, in order.
func Names(contents string) []string {
	found := begin.FindAllStringSubmatch(contents, -1)

	names := make([]string, len(found))
	for i, m := range found {
		names[i] = m[1]
	}

	return names
}

// Splice returns contents with the text of each region replaced by what text
// returns for its name, between empty lines. A region text reports false for is
// another's, and stays as written. It fails naming every region text fails on,
// or that has no end.
func Splice(
	contents string, text func(name string) (body string, ok bool, err error),
) (string, error) {
	var (
		out  strings.Builder
		errs []error
	)

	rest := contents

	for {
		m := begin.FindStringSubmatchIndex(rest)
		if m == nil {
			break
		}

		name, after := rest[m[2]:m[3]], rest[m[1]:]
		out.WriteString(rest[:m[1]])

		rest = after

		body, ok, err := text(name)
		if err != nil {
			errs = append(errs, fmt.Errorf("region %s: %w", name, err))

			continue
		}

		if !ok {
			continue
		}

		end := "\n<!-- END " + name + " -->"

		at := strings.Index(after, end)
		if at < 0 {
			errs = append(errs, fmt.Errorf("region %s has no%s", name, strings.ReplaceAll(end, "\n", " ")))

			continue
		}

		out.WriteString("\n\n" + strings.TrimRight(body, "\n") + "\n")

		rest = after[at:]
	}

	if err := errors.Join(errs...); err != nil {
		return "", err
	}

	out.WriteString(rest)

	return out.String(), nil
}
