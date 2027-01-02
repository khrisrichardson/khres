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
	// RuleFails is a generator that fails on outdated files.
	RuleFails = "outside-fails"
	// RuleIdle is a generator that changes none of them.
	RuleIdle = "outside-idle"
	// RuleUnsettled is a generator that changes what it wrote itself, or fails on it.
	RuleUnsettled = "outside-unsettled"
	// RuleRefuses is a check that fails where all is in order.
	RuleRefuses = "outside-refuses"
)

// Module is a module loaded from its own repository, and what it did elsewhere.
type Module struct {
	// Name is the module's, and Dir its directory in its own repository.
	Name, Dir string
	// Unloaded is why its checks and generators could not be listed, or "" when they were.
	Unloaded string
	// Checks are its checks, but for those of whether a generator's files are up to date.
	Checks []Ended
	// Generators are its generators, and Repairs how each ended on the files of Outdated.
	Generators, Repairs []Ended
	// Passes are how the checks that plant nothing ended on the files of Tidy.
	Passes []Ended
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
	// Keeps is whether all that a generator declares it writes is in its own module, such as
	// the lock of what the module installs. It has nothing to change in another repository.
	Keeps bool
	// Writes are the files that a generator would add or change.
	Writes []string
	// Again is how a generator that wrote something ended when it ran once more on what it
	// wrote, with the files that it would remove among its Writes, or nil.
	Again *Ended
}

// repositoryPath matches what may be a path of a file in a message.
var repositoryPath = regexp.MustCompile(`[\w.@+-]+(?:/[\w.@+-]+)+`)

// portOfAddress matches the end of a host's name with its port, before a path, which without
// the port reads as one address.
var portOfAddress = regexp.MustCompile(`(//[^/\s:]*[\w\]]):\d+/`)

// Judge returns what is wrong with each of modules. holds reports whether the repository
// they come from holds a file or directory of that path.
//
// A check that fails is as it must be: the workspace gives it nothing to judge. One whose
// tool is missing fails too, and what shows that is the check of its module that plants what
// it judges, which has to pass. A generator that fails is as it must be too. Table says how
// each ended.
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

		if i := slices.IndexFunc(e.Writes, func(p string) bool {
			return inside(p, m.Dir) || holds(path.Clean(p))
		}); i >= 0 {
			add(RuleWrites, "writes %s, a file of its own repository, in %s", e.Writes[i], e.Name)
		}
	}

	return slices.Concat(found, m.judgeRepairs(holds), m.judgePasses())
}

// judgePasses returns what is wrong with how m's checks ended where all is in order.
func (m *Module) judgePasses() []checks.Finding {
	var found []checks.Finding

	add := func(format string, args ...any) {
		found = append(found, checks.Finding{
			URI: m.Dir, Rule: RuleRefuses, Message: m.Name + " " + fmt.Sprintf(format, args...),
		})
	}

	for _, e := range m.Passes {
		lacks, idle := judgesNothing[m.Name+" "+e.Name]

		switch {
		case e.Says != "" && !idle:
			add("fails in a repository where all is in order, in %s: %s", e.Name, e.Says)
		case e.Says == "" && idle:
			add("passes in %s, though it is said to have nothing to judge without %s", e.Name, lacks)
		}
	}

	return found
}

// judgeRepairs returns what is wrong with how m's generators ended on outdated files.
func (m *Module) judgeRepairs(holds func(string) bool) []checks.Finding {
	var found []checks.Finding

	add := func(rule, format string, args ...any) {
		found = append(found, checks.Finding{
			URI: m.Dir, Rule: rule, Message: m.Name + " " + fmt.Sprintf(format, args...),
		})
	}

	for _, e := range m.Repairs {
		needs, more := needsMore[m.Name+" "+e.Name]
		own := slices.IndexFunc(e.Writes, func(p string) bool {
			return inside(p, m.Dir) || holds(path.Clean(p))
		})

		asks := named(e.Says, holds)

		switch {
		case asks != "":
			add(RuleNamesPath, "asks for %s, which only its own repository has, on outdated files, "+
				"in %s: %s", asks, e.Name, e.Says)
		case e.Says != "" && !more:
			add(RuleFails, "fails on outdated files, in %s: %s", e.Name, e.Says)
		case own >= 0:
			add(RuleWrites, "writes %s, a file of its own repository, on outdated files, in %s",
				e.Writes[own], e.Name)
		case len(e.Writes) == 0 && !more && !e.Keeps:
			add(RuleIdle, "changes none of the outdated files, in %s", e.Name)
		case len(e.Writes) > 0 && more:
			add(RuleIdle, "changes %s, in %s, though it is said to need %s",
				e.Writes[0], e.Name, needs)
		case e.unsettled() != "":
			add(RuleUnsettled, "%s", e.unsettled())
		}
	}

	return found
}

// isPlanted reports whether e is a check that plants what it judges.
func isPlanted(e Ended) bool { return e.Planted }

// named returns the first path that message names of those that holds has, or "" for none.
func named(message string, holds func(string) bool) string {
	message = portOfAddress.ReplaceAllString(message, "$1/")

	for _, p := range repositoryPath.FindAllString(message, -1) {
		// A message may end a sentence with the path.
		if p = heldBy(strings.TrimRight(p, "."), holds); p != "" {
			return p
		}
	}

	return ""
}

// heldBy returns the end of p that is a path holds has, or "" for none. The path may be
// below where a tool sees the repository, as in mnt/modules. Below a host's name it is part
// of an address, as in github.com/owner/repository/modules, which asks for nothing here.
func heldBy(p string, holds func(string) bool) string {
	p = path.Clean(p)
	if first, _, _ := strings.Cut(p, "/"); strings.Contains(strings.Trim(first, "."), ".") {
		return ""
	}

	for strings.Contains(p, "/") {
		if holds(p) {
			return p
		}

		_, p, _ = strings.Cut(p, "/")
	}

	return ""
}

// Within reports whether each of patterns names files in the directory dir alone, and there
// is one.
func Within(patterns []string, dir string) bool {
	return len(patterns) > 0 && !slices.ContainsFunc(patterns, func(p string) bool {
		return !inside(p, dir)
	})
}

// inside reports whether p is in dir.
func inside(p, dir string) bool { return strings.HasPrefix(path.Clean(p), dir+"/") }

// Table returns how many checks and generators of each of modules ran, as a Markdown table,
// and of the checks how many planted what they judged. A second one says how each of the
// others ended.
func Table(modules []Module) string {
	var counts, ends strings.Builder

	counts.WriteString("| Module | Checks | of which planted | Generators |\n" +
		"| :-- | --: | --: | --: |\n")
	ends.WriteString("\n| Module | Check or generator | Ended |\n| :-- | :-- | :-- |\n")

	for i := range modules {
		m, planted := &modules[i], 0

		for _, e := range slices.Concat(m.Checks, m.Generators) {
			if isPlanted(e) {
				planted++

				continue
			}

			fmt.Fprintf(&ends, "| %s | %s | %s |\n", m.Name, e.Name, e.how())
		}

		for _, e := range m.Repairs {
			fmt.Fprintf(&ends, "| %s | %s, on outdated files | %s |\n", m.Name, e.Name, e.how())
		}

		for _, e := range m.Passes {
			fmt.Fprintf(&ends, "| %s | %s, where all is in order | %s |\n", m.Name, e.Name, e.how())
		}

		fmt.Fprintf(&counts, "| %s | %d | %d | %d |\n",
			m.Name, len(m.Checks), planted, len(m.Generators))
	}

	return counts.String() + ends.String()
}

// longestEnd is how many characters of an error a cell of Table holds.
const longestEnd = 240

// how returns how e ended, for a cell of a Markdown table.
func (e *Ended) how() string {
	switch {
	case e.Says != "":
		text := []rune(strings.ReplaceAll(strings.Join(strings.Fields(e.Says), " "), "|", `\|`))
		if len(text) > longestEnd {
			text = append(text[:longestEnd], '…')
		}

		return "failed: " + string(text)
	case len(e.Writes) > 0:
		return "writes " + strings.Join(e.Writes, ", ") + e.howAgain()
	case e.Keeps:
		return "passed: it writes files of its own module alone"
	default:
		return "passed"
	}
}

// howAgain returns how a generator that wrote something ended on what it wrote, or "" when it
// changed nothing more.
func (e *Ended) howAgain() string {
	switch {
	case e.Again == nil:
		return ""
	case e.Again.Says != "":
		return ", then failed on that"
	case len(e.Again.Writes) > 0:
		return ", then again " + strings.Join(e.Again.Writes, ", ")
	default:
		return ""
	}
}

// unsettled returns what is wrong with how a generator ended on what it wrote itself, or "".
func (e *Ended) unsettled() string {
	switch {
	case e.Again == nil:
		return ""
	case e.Again.Says != "":
		return fmt.Sprintf("fails on what it wrote itself, in %s: %s", e.Name, e.Again.Says)
	case len(e.Again.Writes) > 0:
		return fmt.Sprintf("changes %s again when it runs on what it wrote itself, in %s, so its "+
			"stale check fails on a file that is up to date", e.Again.Writes[0], e.Name)
	default:
		return ""
	}
}
