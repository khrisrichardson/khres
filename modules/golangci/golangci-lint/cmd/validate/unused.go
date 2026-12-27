// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/sync/errgroup"

	"github.com/khrisrichardson/khres/modules/golangci/golangci-lint/pkg/configuration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/collection"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"

	"dagger/golangci-lint-validate/internal/dagger"
	golangcilint "dagger/golangci-lint-validate/internal/dagger/clients/golangci-lint"
)

const (
	// derivedConfig is the configuration a count runs with, beside the one it
	// is derived from, since golangci-lint reads paths relative to it.
	derivedConfig = ".golangci-exclusions.json"
	// typecheck is the linter golangci-lint reports a package that does not
	// compile as, which the linters that need its types then leave out.
	typecheck = "typecheck"
	// lintsAtOnce is how many modules a count lints at a time: golangci-lint
	// uses every core, and holds the types of all a module imports.
	lintsAtOnce = 4
)

// UnusedExclusions lists each exclusion rule of the workspace's golangci-lint
// configurations that suppresses nothing in any Go module, with its file and
// line, under how many modules it was counted in.
//
// The counts are golangci-lint's own. It lints each module with the
// configuration it uses there, in which each linter of a rule, and each
// alternative its path lists, is a rule of its own, so one file of a list is
// counted apart from the others. It takes the first rule that matches a
// finding, so one that an earlier rule always answers for suppresses nothing.
//
// With refuse it fails when it lists one. Without, it is a list to read: a rule
// may be unused because it is for a file of another platform or build tag,
// which this run did not lint. A module that does not lint or compile is an
// error, since what its exclusions suppress is then not known. Entries that
// exclude by path alone, those of linters.exclusions.paths and paths-except,
// are not rules: it says how many there are, and counts none.
func (*GolangciLintValidate) UnusedExclusions(
	ctx context.Context,
	ws *dagger.Workspace,
	// The directories of the Go modules to count in, or all when none is
	// given. An exclusion unused in some may be used in the others.
	// +optional
	modules []string,
	// A value made for this one run. golangci-lint runs again for a new one.
	// +optional
	nonce string,
	// Fail when an exclusion suppresses nothing, as a scheduled run does. It
	// needs every module, since one left out may use what the others do not.
	// +optional
	refuse bool,
) (string, error) {
	if refuse && len(modules) > 0 {
		return "", errors.New("refuse counts in every Go module, so it takes no modules")
	}

	keys, root, err := collection.Root(ctx, ws, modulesFiles)
	if err != nil {
		return "", err
	}

	if modules, err = countedIn(modules, keys); err != nil {
		return "", err
	}

	files, err := root.Glob(ctx, configuration.Files)
	if err != nil {
		return "", fmt.Errorf("find golangci-lint's configurations: %w", err)
	}

	configs, err := usedConfigs(ctx, root, files)
	if err != nil {
		return "", err
	}

	if len(configs) == 0 {
		return "", errors.New("the workspace has no golangci-lint configuration, so it excludes nothing")
	}

	governs := func(module string) string { return configuration.Governing(module, configs) }

	counts := make([]count, 0, len(configs))

	for _, config := range configs {
		c := count{
			config: config,
			modules: slices.DeleteFunc(slices.Clone(modules), func(module string) bool {
				return governs(module) != config
			}),
		}

		for _, key := range keys {
			if governs(key) == config {
				c.governed++
			}
		}

		if err := c.run(ctx, root, nonce); err != nil {
			return "", err
		}

		counts = append(counts, c)
	}

	return reportOf(counts, refuse)
}

// countedIn returns the Go modules to count in: modules, each of which must be one of
// keys, or all of keys when there are none.
func countedIn(modules, keys []string) ([]string, error) {
	for _, module := range modules {
		if !slices.Contains(keys, module) {
			return nil, fmt.Errorf("%s: the workspace has no such Go module", module)
		}
	}

	if len(modules) == 0 {
		return keys, nil
	}

	return modules, nil
}

// reportOf returns what counts found. With refuse, that is an error when an exclusion
// suppresses nothing.
func reportOf(counts []count, refuse bool) (string, error) {
	var report strings.Builder

	unused := 0

	for i := range counts {
		report.WriteString(counts[i].String())
		unused += len(counts[i].unused)
	}

	if refuse && unused > 0 {
		return "", fmt.Errorf("remove each exclusion that suppresses nothing, %d in all:\n%s",
			unused, report.String())
	}

	return report.String(), nil
}

// count is what the exclusions of one configuration suppress.
type count struct {
	// config is the configuration, and modules the Go modules counted in, of
	// the governed ones golangci-lint uses it in.
	config   string
	modules  []string
	governed int
	// exclusions are the configuration's, unused those that suppressed nothing,
	// and uncounted how many entries exclude by path alone.
	exclusions, unused []exclusion
	uncounted          int
}

// String returns what c found, as UnusedExclusions prints it.
func (c *count) String() string {
	if len(c.modules) == 0 {
		return c.config + ": not counted, since it governs none of the Go modules\n"
	}

	var s strings.Builder

	fmt.Fprintf(&s, "%s: %d of %d exclusions suppress nothing, counted in %d of its %d Go modules\n",
		c.config, len(c.unused), len(c.exclusions), len(c.modules), c.governed)

	if len(c.modules) < c.governed {
		s.WriteString("  a module left out may still use them\n")
	}

	if c.uncounted > 0 {
		fmt.Fprintf(&s, "  not counted: %d entries that exclude by path alone\n", c.uncounted)
	}

	for _, e := range c.unused {
		at := c.config
		if e.line > 0 {
			at = fmt.Sprintf("%s:%d", at, e.line)
		}

		fmt.Fprintf(&s, "%s: %s\n", at, &e.exclusionRule)
	}

	return s.String()
}

// run lints each module of c and fills in what its exclusions suppressed.
func (c *count) run(ctx context.Context, root *dagger.Directory, nonce string) error {
	contents, err := root.File(c.config).Contents(ctx)
	if err != nil {
		return fmt.Errorf("read %s: %w", c.config, err)
	}

	var derived []byte

	c.exclusions, derived, c.uncounted, err = exclusionsOf(c.config, []byte(contents))
	if err != nil {
		return err
	}

	if len(c.exclusions) == 0 || len(c.modules) == 0 {
		return nil
	}

	tallies := make([]map[string]int, len(c.modules))

	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(lintsAtOnce)

	for i, module := range c.modules {
		g.Go(func() error {
			source, err := collection.Source(gctx, root, modulesFiles, module)
			if err != nil {
				return fmt.Errorf("%s: %w", module, err)
			}

			m := &GoModule{Path: module, Source: source}

			tallies[i], err = m.suppressed(gctx, c, string(derived), nonce)
			if err != nil {
				return fmt.Errorf("%s: %w", module, err)
			}

			return nil
		})
	}

	if err := g.Wait(); err != nil {
		return err
	}

	c.unused = unused(c.exclusions, tallies)

	return nil
}

// suppressed returns how many findings each exclusion of c suppresses in the
// module, linted with derived, c's configuration with each a rule of its own.
func (m *GoModule) suppressed(
	ctx context.Context, c *count, derived, nonce string,
) (map[string]int, error) {
	config := path.Join(path.Dir(c.config), derivedConfig)

	relative, err := filepath.Rel(m.Path, config)
	if err != nil {
		return nil, fmt.Errorf("find %s: %w", config, err)
	}

	given := &GoModule{Path: m.Path, Source: m.Source.WithNewFile(config, derived)}
	lint := golangcilint.New(golangcilint.GolangciLintOpts{Source: given.Source, Path: given.Path})
	_, ctr := given.toolchain(lint, nonce)

	ran := lint.WithCtr(ctr).Run().
		WithExec([]string{"--verbose", "--config=" + relative, "--output.sarif.path=" + sarifReport}).
		Container(golangcilint.GolangciLintCommandContainerOpts{Expect: dagger.ReturnTypeAny})

	code, err := ran.ExitCode(ctx)
	if err != nil {
		return nil, err
	}

	log, err := ran.Stderr(ctx)
	if err != nil {
		return nil, err
	}

	if code != 0 && code != issuesFound {
		return nil, fmt.Errorf("golangci-lint exited %d: %s", code, log)
	}

	report, err := ran.File(sarifReport).Contents(ctx)
	if err != nil {
		return nil, err
	}

	if err := compiled(report); err != nil {
		return nil, err
	}

	return tally(log, c.exclusions)
}

// compiled returns an error when report, golangci-lint's SARIF, says that a
// package did not compile.
func compiled(report string) error {
	results, err := outcome.Results(report)
	if err != nil {
		return fmt.Errorf("golangci-lint: %w", err)
	}

	for _, result := range results {
		if result.RuleID != nil && *result.RuleID == typecheck {
			return errors.New("it does not compile, so golangci-lint did not lint all of it")
		}
	}

	return nil
}
