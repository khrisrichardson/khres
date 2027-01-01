// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package module

import (
	"context"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// Embeds stands, among the patterns a Files reads, for the files the
// workspace's Go packages embed, which their //go:embed directives name:
// Embedded finds them. It is optional: most Go packages embed nothing, and
// what they embed only accompanies the Go files a reader examines.
const Embeds = "go:embed"

// embedDirective begins a line that embeds files in a Go package.
const embedDirective = "//go:embed"

// Embedded returns the patterns of the files the Go packages of source embed,
// each as its //go:embed names it, joined to the directory of its package.
// A pattern may name a directory, which embeds what it holds, so each is
// given as itself and as everything below it.
func Embedded(ctx context.Context, source tree.Tree) ([]string, error) {
	matches, err := source.Search(
		ctx, regexp.QuoteMeta(embedDirective), []string{GoSources},
	)
	if err != nil {
		return nil, fmt.Errorf("find %s: %w", embedDirective, err)
	}

	// A file is read once, however many of its lines match: the matches come
	// sorted by file.
	files := make([]string, 0, len(matches))
	for _, m := range matches {
		files = append(files, m.File)
	}

	files = slices.Compact(files)

	var (
		mu   sync.Mutex
		out  []string
		errs = make([]error, len(files))
		wg   sync.WaitGroup
	)
	for i, file := range files {
		wg.Go(func() {
			contents, err := source.Contents(ctx, file)
			if err != nil {
				errs[i] = err

				return
			}

			patterns, err := embeds(file, contents)

			mu.Lock()
			defer mu.Unlock()

			out, errs[i] = append(out, patterns...), err
		})
	}

	wg.Wait()

	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}

	slices.Sort(out)

	return slices.Compact(out), nil
}

// embeds returns the patterns the //go:embed directives of file, a Go file
// with contents, name, joined to its directory, each as itself and as
// everything below it.
func embeds(file, contents string) ([]string, error) {
	var out []string

	for n, line := range strings.Split(contents, "\n") {
		args, ok := strings.CutPrefix(strings.TrimSpace(line), embedDirective)
		if !ok || args != "" && args[0] != ' ' && args[0] != '\t' {
			continue
		}

		patterns, err := embedArgs(args)
		if err != nil {
			return nil, fmt.Errorf("%s:%d: %w", file, n+1, err)
		}

		for _, p := range patterns {
			p = path.Join(tree.Exactly(path.Dir(file)), strings.TrimPrefix(p, "all:"))
			out = append(out, p, p+"/**")
		}
	}

	return out, nil
}

// embedArgs returns the patterns of a //go:embed directive's arguments: each
// bare, or a Go string literal, quoted or raw, as go build reads them.
func embedArgs(args string) ([]string, error) {
	var out []string

	for args = strings.TrimSpace(args); args != ""; args = strings.TrimSpace(args) {
		var arg string

		switch args[0] {
		case '"', '`':
			quoted, err := strconv.QuotedPrefix(args)
			if err != nil {
				return nil, fmt.Errorf("%s %s: %w", embedDirective, args, err)
			}

			lit, err := strconv.Unquote(quoted)
			if err != nil {
				return nil, fmt.Errorf("%s %s: %w", embedDirective, args, err)
			}

			arg, args = lit, args[len(quoted):]
		default:
			end := strings.IndexAny(args, " \t")
			if end < 0 {
				end = len(args)
			}

			arg, args = args[:end], args[end:]
		}

		out = append(out, arg)
	}

	return out, nil
}
