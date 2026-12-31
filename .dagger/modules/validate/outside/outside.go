// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package outside judges how modules worked in a workspace that holds nothing of the
// repository they come from.
//
// It reads what each check and generator of a module did there, and finds the ways in which
// the module still depends on its own repository.
package outside

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"
)

// The rules of what Judge finds.
const (
	// RuleUnloaded is a module that doesn't load, or whose checks can't be listed.
	RuleUnloaded = "outside-unloaded"
	// RuleControls is a check that plants what it judges, and fails.
	RuleControls = "outside-controls"
	// RuleUncontrolled is a module with a check of what it is given, and none that plants it.
	RuleUncontrolled = "outside-uncontrolled"
	// RuleNamesPath is a check or generator that asks for a file of its own repository.
	RuleNamesPath = "outside-names-path"
	// RuleWrites is a generator that writes a file of its own repository.
	RuleWrites = "outside-writes"
)

// Module is a module loaded from its own repository, and what it did elsewhere.
type Module struct {
	// Name is the module's, and Dir its directory in its own repository.
	Name, Dir string
	// Unloaded is why its checks and generators could not be listed, or "" when they were.
	Unloaded string
	// Checks are its checks, but for those of whether a generator's files are up to date.
	Checks []Ended
	// Generators are its generators.
	Generators []Ended
}

// Ended is how a check or a generator ended.
type Ended struct {
	// Name is its path below the module's, as modules/lint.
	Name string
	// Says is its error, or "" when it passed.
	Says string
	// Planted is whether a check takes nothing to judge, so that it plants its own: the
	// controls of its module, or one that is its own control. It passes anywhere.
	Planted bool
	// Writes are the files that a generator would add or change.
	Writes []string
}

// repositoryPath matches what may be a path of a file in a message.
var repositoryPath = regexp.MustCompile(`[\w.@+-]+(?:/[\w.@+-]+)+`)

// Judge returns what is wrong with each of modules. holds reports whether the repository
// they come from holds a file or directory of that path.
//
// A check that ends could not run is as it must be: the workspace gives it nothing to
// judge. So is a generator that fails, or that writes a file which any workspace may have.
func Judge(modules []Module, holds func(string) bool) []checks.Finding {
	found := make([]checks.Finding, 0, len(modules))

	for i := range modules {
		m := &modules[i]

		found = append(found, m.judge(holds)...)
	}

	return found
}

// judge returns what is wrong with m.
func (m *Module) judge(holds func(string) bool) []checks.Finding {
	var found []checks.Finding

	add := func(rule, format string, args ...any) {
		found = append(found, checks.Finding{
			URI: m.Dir, Rule: rule, Message: m.Name + " " + fmt.Sprintf(format, args...),
		})
	}

	if m.Unloaded != "" {
		add(RuleUnloaded, "can't be used from another repository: %s", m.Unloaded)

		return found
	}

	if len(m.Checks) > 0 && !slices.ContainsFunc(m.Checks, isPlanted) {
		add(RuleUncontrolled, "has checks and none that plants what they judge, so nothing shows "+
			"that they work")
	}

	for _, e := range slices.Concat(m.Checks, m.Generators) {
		if isPlanted(e) {
			if e.Says != "" {
				add(RuleControls, "fails in another repository on what %s plants: %s", e.Name, e.Says)
			}

			continue
		}

		if p := named(e.Says, holds); p != "" {
			add(RuleNamesPath, "asks for %s, which only its own repository has, in %s: %s",
				p, e.Name, e.Says)
		}

		if i := slices.IndexFunc(e.Writes, func(p string) bool { return within(p, m.Dir) }); i >= 0 {
			add(RuleWrites, "writes %s, a file of its own repository, in %s", e.Writes[i], e.Name)
		}
	}

	return found
}

// isPlanted reports whether e is a check that plants what it judges.
func isPlanted(e Ended) bool { return e.Planted }

// named returns the first path that message names of those that holds has, or "" for none.
func named(message string, holds func(string) bool) string {
	for _, p := range repositoryPath.FindAllString(message, -1) {
		// A message may end a sentence with the path.
		if p = strings.TrimRight(p, "."); holds(p) {
			return p
		}
	}

	return ""
}

// within reports whether p is in dir.
func within(p, dir string) bool { return strings.HasPrefix(path.Clean(p), dir+"/") }

// Table returns how many checks and generators of each of modules ran, as a Markdown table,
// and of the checks how many planted what they judged.
func Table(modules []Module) string {
	var b strings.Builder

	b.WriteString("| Module | Checks | of which planted | Generators |\n| :-- | --: | --: | --: |\n")

	for i := range modules {
		m, planted := &modules[i], 0

		for _, c := range m.Checks {
			if isPlanted(c) {
				planted++
			}
		}

		fmt.Fprintf(&b, "| %s | %d | %d | %d |\n", m.Name, len(m.Checks), planted, len(m.Generators))
	}

	return b.String()
}
