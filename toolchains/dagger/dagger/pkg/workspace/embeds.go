// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"

	"dagger.io/dagger/core"
)

// GoEmbeds stands, among the patterns a Files reads, for the files the
// workspace's Go packages embed, which their //go:embed directives name and
// Embedded finds.
const GoEmbeds = "go:embed"

// embedDirective begins a line that embeds files in a Go package.
const embedDirective = "//go:embed"

// Embedded returns the patterns of the files the Go packages of dir embed,
// each as its //go:embed names it, joined to the directory of its package.
// A pattern may name a directory, which embeds what it holds, so each is
// given as itself and as everything below it.
func Embedded(ctx context.Context, dir *core.Directory) ([]string, error) {
	results, err := dir.Search(ctx, embedDirective, core.DirectorySearchOpts{
		Globs: []string{GoSources}, Literal: true, FilesOnly: true,
	})
	if err != nil {
		return nil, fmt.Errorf("find %s: %w", embedDirective, err)
	}
	var (
		mu   sync.Mutex
		out  []string
		errs = make([]error, len(results))
		wg   sync.WaitGroup
	)
	for i, r := range results {
		wg.Go(func() {
			file, err := r.FilePath(ctx)
			if err != nil {
				errs[i] = err
				return
			}
			contents, err := dir.File(file).Contents(ctx)
			if err != nil {
				errs[i] = fmt.Errorf("read %s: %w", file, err)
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
			p = path.Join(path.Dir(file), strings.TrimPrefix(p, "all:"))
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
