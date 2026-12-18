// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package reconcile

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"dagger.io/dagger/core"
	"golang.org/x/sync/errgroup"
)

// A Woke is what the change of one commit woke.
type Woke struct {
	// Commit is the commit's hash.
	Commit string
	// Generators and Checks hold, for each generator and check the change
	// woke, the paths of the change that woke it.
	Generators map[string][]string
	Checks     map[string][]string
}

// replaying is how many commits History replays at once.
const replaying = 4

// History returns what the change of each of commits woke, against its first
// parent, in the order of commits: the generators Reach finds and the checks
// Checks finds. Both are found as ws declares them now, so History answers
// what each change would wake today, which is what a change to a declaration
// is judged by. A check covered names is left out, as Checks leaves it out.
func History(
	ctx context.Context, ws *core.Workspace, commits []core.GitCommit, covered []string,
) ([]Woke, error) {
	out := make([]Woke, len(commits))
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(replaying)

	for i := range commits {
		g.Go(func() error {
			w, err := replay(gctx, ws, &commits[i], covered)
			out[i] = w

			return err
		})
	}

	return out, g.Wait()
}

// replay returns what the change of c woke, but the checks covered names.
func replay(
	ctx context.Context, ws *core.Workspace, c *core.GitCommit, covered []string,
) (Woke, error) {
	sha, err := c.SHA(ctx)
	if err != nil {
		return Woke{}, err
	}

	change := c.Changes()

	r, err := Reach(ctx, ws, change)
	if err != nil {
		return Woke{}, fmt.Errorf("%s: %w", sha, err)
	}

	planned, err := Checks(ctx, ws, change, false, covered)
	if err != nil {
		return Woke{}, fmt.Errorf("%s: %w", sha, err)
	}

	w := Woke{Commit: sha, Generators: r.Why, Checks: make(map[string][]string, len(planned))}
	for _, p := range planned {
		w.Checks[p.Name] = p.Why
	}

	return w, nil
}

// Tally returns, in Markdown, how many of wakes woke each generator and each
// check, the most woken first, and the paths that woke it most often, each
// path counted once a commit. With durations, the seconds each module's check
// job took, it adds a table of the check jobs: how many of wakes woke a check
// of each module, and the minutes of CI those took, the most first.
func Tally(wakes []Woke, durations map[string]int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "**Wakes:** %d %s.\n", len(wakes), plural(len(wakes), "commit"))
	gens := make([]map[string][]string, len(wakes))

	checks := make([]map[string][]string, len(wakes))
	for i, w := range wakes {
		gens[i], checks[i] = w.Generators, w.Checks
	}

	tallyTable(&b, "Generator", gens)
	tallyTable(&b, "Check", checks)

	if len(durations) > 0 {
		jobTable(&b, wakes, durations)
	}

	return b.String()
}

// topPaths is how many of the paths that woke a generator or check most often
// its row names.
const topPaths = 3

// tallyTable writes to b the table of what, each row one of what that a
// commit of woke woke, with the paths that woke it, out of every commit.
func tallyTable(b *strings.Builder, what string, woke []map[string][]string) {
	n := len(woke)
	count := map[string]int{}
	paths := map[string]map[string]int{}

	for _, w := range woke {
		for name, why := range w {
			count[name]++
			if paths[name] == nil {
				paths[name] = map[string]int{}
			}

			for _, p := range slices.Compact(slices.Sorted(slices.Values(why))) {
				paths[name][p]++
			}
		}
	}

	if len(count) == 0 {
		return
	}

	fmt.Fprintf(b, "\n| %s | Woken | Most often by |\n| :-- | --: | :-- |\n", what)

	for _, name := range byCount(count) {
		fmt.Fprintf(b, "| `%s` | %d of %d | %s |\n", name, count[name], n, top(paths[name]))
	}
}

// jobTable writes to b the table of the check jobs of wakes, by module, with
// the seconds of durations each job took.
func jobTable(b *strings.Builder, wakes []Woke, durations map[string]int) {
	count := map[string]int{}

	for _, w := range wakes {
		modules := map[string]bool{}

		for name := range w.Checks {
			module, _, _ := strings.Cut(name, "/")
			modules[module] = true
		}

		for module := range modules {
			count[module]++
		}
	}

	minutes := map[string]int{}
	for module, n := range count {
		minutes[module] = (n*durations[module] + 30) / 60
	}

	b.WriteString("\n| Check job | Woken | Job (s) | CI (min) |\n| :-- | --: | --: | --: |\n")

	for _, module := range byCount(minutes) {
		fmt.Fprintf(b, "| `%s` | %d | %d | %d |\n",
			module, count[module], durations[module], minutes[module])
	}
}

// byCount returns the keys of count, the highest first, ties by name.
func byCount(count map[string]int) []string {
	return slices.SortedFunc(maps.Keys(count), func(a, b string) int {
		return cmp.Or(cmp.Compare(count[b], count[a]), cmp.Compare(a, b))
	})
}

// top returns the topPaths of paths counted most often, each with its count,
// and how many more, or a dash for none: a change to what every commit
// reaches, such as the Git history, names no path.
func top(paths map[string]int) string {
	if len(paths) == 0 {
		return "—"
	}

	names := byCount(paths)
	shown := names[:min(len(names), topPaths)]

	parts := make([]string, len(shown))
	for i, p := range shown {
		parts[i] = fmt.Sprintf("%#q (%d)", p, paths[p])
	}

	s := strings.Join(parts, ", ")
	if more := len(names) - len(shown); more > 0 {
		s += fmt.Sprintf(" and %d more", more)
	}

	return s
}
