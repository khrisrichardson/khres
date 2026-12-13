// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// fencedBlock returns the pattern of a fenced Markdown block whose info string
// starts with one of langs, without its fence's indent: its opening fence, its
// body, and its closing fence.
func fencedBlock(langs ...string) *regexp.Regexp {
	return regexp.MustCompile("(?m)^(```(?:" + strings.Join(langs, "|") +
		")[^\n]*\n)((?:[^`][^\n]*\n|\n)*?)(```)$")
}

// spliceBlocks returns in, a Markdown file, with the body of each block that
// block, a fencedBlock, matches replaced by what body returns for it, given
// the block's index among them and its body. It fails naming the line of every
// block body fails on.
func spliceBlocks(
	in string, block *regexp.Regexp, body func(i int, body string) (string, error),
) (string, error) {
	var (
		b    strings.Builder
		errs []error
	)

	last := 0

	for i, m := range block.FindAllStringSubmatchIndex(in, -1) {
		got, err := body(i, in[m[4]:m[5]])
		if err != nil {
			line := strings.Count(in[:m[0]], "\n") + 1
			errs = append(errs, fmt.Errorf("line %d: %w", line, err))

			continue
		}

		b.WriteString(in[last:m[4]])
		b.WriteString(got)

		last = m[5]
	}

	if len(errs) > 0 {
		return "", errors.Join(errs...)
	}

	b.WriteString(in[last:])

	return b.String(), nil
}
