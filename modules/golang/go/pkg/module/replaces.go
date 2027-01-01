// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package module

import (
	"context"
	"fmt"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/mod/modfile"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
)

// WorkspaceReplaces is a go.mod's replaces of another module of the repository
// by its directory, which builds it from its source: the directive, or the block
// of them, below the comment WithReplaces writes. Go reads no replace but the main
// module's, so a module needs one for every module of the repository it builds
// with, not only those it requires itself. A replace by a directory without that
// comment, as of a module by a fork beside it, belongs to whoever wrote it.
// GoReplaces is another kind: a module replaced by itself at a version, which
// holds it there.
func WorkspaceReplaces() declaration.Part {
	return workspaceReplaces.Part()
}

// workspaceReplacesComment is the reason above the block of a go.mod's
// workspace replaces, and what tells them from any other replace by a directory.
const workspaceReplacesComment = "// The workspace's own modules, which are not published: " +
	"each builds from its\n// source here.\n"

// LocalReplaces returns the directories the replace directives of the go.mod
// at file, holding contents, name, relative to the workspace's root. It parses
// strictly, since a lax parse, as of a dependency's go.mod, leaves replace
// directives out.
func LocalReplaces(file, contents string) ([]string, error) {
	replaced, err := localReplacements(file, contents)
	if err != nil {
		return nil, err
	}

	var dirs []string
	for _, r := range replaced {
		dirs = append(dirs, r.dir)
	}

	return dirs, nil
}

// localReplacements returns what LocalReplaces does, each directory with the module that the
// directive replaces by it.
func localReplacements(file, contents string) ([]replacement, error) {
	f, err := modfile.Parse(file, []byte(contents), nil)
	if err != nil {
		return nil, fmt.Errorf("parse the replace directives of %s: %w", file, err)
	}

	var replaced []replacement

	for _, r := range f.Replace {
		if modfile.IsDirectoryPath(r.New.Path) {
			replaced = append(replaced, replacement{
				module: r.Old.Path, dir: path.Join(path.Dir(file), r.New.Path),
			})
		}
	}

	return replaced, nil
}

// GoModContents returns the contents of each go.mod of dir, by the directory of
// its module.
func GoModContents(ctx context.Context, dir *core.Directory) (map[string]string, error) {
	return GoModContentsIn(ctx, treedirectory.Tree{Directory: dir})
}

// GoModContentsIn returns those of source as GoModContents returns those of a
// directory.
func GoModContentsIn(ctx context.Context, source tree.Tree) (map[string]string, error) {
	files, err := source.Glob(ctx, GoMods)
	if err != nil {
		return nil, fmt.Errorf("find %s: %w", GoMods, err)
	}

	out := make(map[string]string, len(files))
	for _, f := range files {
		if out[path.Dir(f)], err = source.Contents(ctx, f); err != nil {
			return nil, err
		}
	}

	return out, nil
}

// ReplacesFor returns what WorkspaceReplaces holds of the module in dir: each
// module of the repository it requires, or that one of those requires, in turn,
// by its path, with its directory relative to dir. mods holds the go.mod of
// every module of the repository, by its directory, as GoModContents returns
// them.
func ReplacesFor(dir string, mods map[string]string) (map[string]string, error) {
	return ReplacesWith(dir, mods, nil)
}

// ReplacesWith returns what ReplacesFor does, counting among what each module
// requires what unrequired holds of it: the modules of the repository its
// packages import and its go.mod does not require yet, by its directory, as
// registration.Unrequired returns them. So a module that imports another
// before its go.mod requires it has the replace go mod tidy needs to add the
// requirement.
func ReplacesWith(
	dir string, mods map[string]string, unrequired map[string][]string,
) (map[string]string, error) {
	requires := map[string][]string{} // by directory
	dirs := map[string][]string{}     // by module path

	for d, contents := range mods {
		f, err := modfile.ParseLax(path.Join(d, "go.mod"), []byte(contents), nil)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", path.Join(d, "go.mod"), err)
		}

		if f.Module == nil {
			return nil, fmt.Errorf("%s names no module", path.Join(d, "go.mod"))
		}

		for _, r := range f.Require {
			requires[d] = append(requires[d], r.Mod.Path)
		}

		requires[d] = append(requires[d], unrequired[d]...)

		dirs[f.Module.Mod.Path] = append(dirs[f.Module.Mod.Path], d)
	}

	if _, ok := mods[dir]; !ok {
		return nil, fmt.Errorf("no go.mod in %s", dir)
	}

	out := map[string]string{}
	seen := map[string]bool{dir: true}

	queue := slices.Clone(requires[dir])
	for len(queue) > 0 {
		p := queue[0]
		queue = queue[1:]

		ds := dirs[p]
		if _, done := out[p]; done || len(ds) == 0 {
			continue
		}

		if len(ds) > 1 {
			slices.Sort(ds)

			return nil, fmt.Errorf("%s requires %s, which more than one module of the workspace is: %s",
				path.Join(dir, "go.mod"), p, strings.Join(ds, ", "))
		}

		if seen[ds[0]] {
			continue
		}

		seen[ds[0]] = true

		rel, err := filepath.Rel(dir, ds[0])
		if err != nil {
			return nil, err
		}

		rel = filepath.ToSlash(rel)
		if !strings.HasPrefix(rel, "../") {
			rel = "./" + rel
		}

		out[p] = rel

		queue = append(queue, requires[ds[0]]...)
	}

	return out, nil
}

// WithReplaces returns the go.mod contents with replaces, by module path, as
// its workspace replaces: in one block, sorted, or on one line when there is
// one, as go mod tidy writes them, with their reason above, where the first of
// them stood, or after the requirements, and none when replaces is empty. It
// leaves out a module that a replace of contents which is no workspace replace
// already replaces at every version, since Go refuses two.
func WithReplaces(contents string, replaces map[string]string) string {
	lines := strings.SplitAfter(contents, "\n")
	spans, _ := workspaceReplaceSpans(lines)
	kept := replacedModules(outsideOf(lines, spans))

	replaces = maps.Clone(replaces)
	maps.DeleteFunc(replaces, func(p, _ string) bool { return kept[p] })

	var block strings.Builder

	switch paths := slices.Sorted(maps.Keys(replaces)); len(paths) {
	case 0:
	case 1:
		// One replace is a line of its own, as go mod tidy writes it.
		fmt.Fprintf(&block, "\n%sreplace %s => %s\n",
			workspaceReplacesComment, paths[0], replaces[paths[0]])
	default:
		block.WriteString("\n" + workspaceReplacesComment + "replace (\n")

		for _, p := range paths {
			fmt.Fprintf(&block, "\t%s => %s\n", p, replaces[p])
		}

		block.WriteString(")\n")
	}

	if len(spans) == 0 {
		if !strings.HasSuffix(contents, "\n") && contents != "" {
			contents += "\n"
			lines = strings.SplitAfter(contents, "\n")
		}

		at := afterRequires(lines)

		return strings.Join(lines[:at], "") + block.String() + strings.Join(lines[at:], "")
	}

	var out strings.Builder

	last := 0
	for i, s := range spans {
		out.WriteString(strings.Join(lines[last:s[0]], ""))

		if i == 0 {
			out.WriteString(block.String())
		}

		last = s[1]
	}

	out.WriteString(strings.Join(lines[last:], ""))

	return out.String()
}

// replacedModules returns the paths of the modules that a replace directive of the
// go.mod contents replaces at every version.
func replacedModules(contents string) map[string]bool {
	out := map[string]bool{}
	inBlock := false

	for line := range strings.Lines(contents) {
		text, _, _ := strings.Cut(line, "//")
		text = strings.TrimSpace(text)

		entry, directive := afterReplace(text)

		switch {
		case directive && entry == "(":
			inBlock = true
		case text == ")":
			inBlock = false
		case directive || inBlock:
			from, _, _ := strings.Cut(entry, "=>")
			if module := strings.Fields(from); len(module) == 1 {
				out[strings.Trim(module[0], "\"`")] = true
			}
		}
	}

	return out
}

// afterReplace returns what follows the keyword of text, a line of a go.mod, when it is a
// replace directive or opens a block of them, which is then "(", and text and false otherwise.
// Go takes any space after the keyword, and needs none before a parenthesis.
func afterReplace(text string) (string, bool) {
	rest, ok := strings.CutPrefix(text, "replace")
	if !ok || !strings.HasPrefix(rest, "(") && strings.TrimLeft(rest, " \t") == rest {
		return text, false
	}

	return strings.TrimSpace(rest), true
}

// outsideOf returns the text of lines without those of spans.
func outsideOf(lines []string, spans [][2]int) string {
	var b strings.Builder

	last := 0
	for _, s := range spans {
		b.WriteString(strings.Join(lines[last:s[0]], ""))
		last = s[1]
	}

	b.WriteString(strings.Join(lines[last:], ""))

	return b.String()
}

// afterRequires returns the index of the line after a go.mod's last require
// directive, or after its last line when it has none.
func afterRequires(lines []string) int {
	at := len(lines)
	inBlock := false

	for i, line := range lines {
		text := strings.TrimSpace(line)
		switch {
		case text == "require (":
			inBlock = true
		case inBlock && text == ")":
			inBlock = false
			at = i + 1
		case !inBlock && strings.HasPrefix(text, "require "):
			at = i + 1
		}
	}

	return at
}

// maskWorkspaceReplaces masks a go.mod's workspace replaces: their lines are
// left out, with the block and comment that hold them and the blank line
// before, so where they stand, and whether they are there at all, is theirs.
func maskWorkspaceReplaces(contents string) (declaration.Masked, error) {
	lines := strings.SplitAfter(contents, "\n")
	spans, found := workspaceReplaceSpans(lines)

	return declaration.Masked{
		Text: outsideOf(lines, spans), Values: found, Ranges: workspaceReplaceRanges(lines, spans),
	}, nil
}

// workspaceReplaceRanges returns where the workspace replaces of spans, as
// workspaceReplaceSpans returns them of lines, are: each directive but its keyword, and
// with it the comments above it, or for the last of a span those below it too.
func workspaceReplaceRanges(lines []string, spans [][2]int) []declaration.Range {
	starts := make([]int, len(lines)+1)
	for i, line := range lines {
		starts[i+1] = starts[i] + len(line)
	}

	var ranges []declaration.Range

	for _, s := range spans {
		name, unnamed := "", len(ranges)

		for i := s[0]; i < s[1]; i++ {
			text := strings.TrimLeft(lines[i], " \t")
			if strings.HasPrefix(text, "//") {
				ranges = append(ranges, declaration.Range{Name: name, From: starts[i], To: starts[i+1]})

				continue
			}

			entry := strings.TrimPrefix(text, "replace ")

			v, ok := dirReplace(entry)
			if !ok {
				continue
			}

			name = v.Name
			ranges = append(ranges, declaration.Range{
				Name: name, From: starts[i+1] - len(entry), To: starts[i+1],
			})

			for ; unnamed < len(ranges); unnamed++ {
				ranges[unnamed].Name = name
			}
		}
	}

	return ranges
}

// workspaceReplaceSpans returns the spans of lines, [start, end), that a
// go.mod's workspace replaces take, each with the blank line before it, and
// the replaces, by module path, with their directories: a block whose every
// directive replaces a module by a directory, and each such directive on a line of
// its own, right below workspaceReplacesComment, which is part of the span.
func workspaceReplaceSpans(lines []string) (spans [][2]int, found []declaration.Value) {
	for i := 0; i < len(lines); i++ {
		text := strings.TrimSpace(lines[i])

		start, ok := commentedAt(lines, i)
		if !ok {
			continue
		}

		var (
			end     int
			entries []declaration.Value
		)

		switch {
		case text == "replace (":
			if entries, end = dirReplaceBlock(lines, i); entries == nil {
				continue
			}
		case strings.HasPrefix(text, "replace "):
			v, ok := dirReplace(strings.TrimPrefix(text, "replace "))
			if !ok {
				continue
			}

			entries, end = []declaration.Value{v}, i+1
		default:
			continue
		}

		if start > 0 && strings.TrimSpace(lines[start-1]) == "" {
			start--
		}

		spans = append(spans, [2]int{start, end})
		found = append(found, entries...)
		i = end - 1
	}

	slices.SortFunc(found, func(a, b declaration.Value) int { return strings.Compare(a.Name, b.Name) })

	return spans, found
}

// commentedAt returns where workspaceReplacesComment starts right above lines[i], and
// false when it does not stand there.
func commentedAt(lines []string, i int) (start int, ok bool) {
	comment := strings.Split(strings.TrimSpace(workspaceReplacesComment), "\n")

	start = i - len(comment)
	if start < 0 {
		return 0, false
	}

	for j, want := range comment {
		if strings.TrimSpace(lines[start+j]) != want {
			return 0, false
		}
	}

	return start, true
}

// dirReplaceBlock returns the directives of the replace block that opens at
// lines[i], with the index of the line after the block, when the block is
// closed, holds a directive, and replaces only modules by directories; it
// returns none otherwise.
func dirReplaceBlock(lines []string, i int) (entries []declaration.Value, end int) {
	j := i + 1
	for ; j < len(lines) && strings.TrimSpace(lines[j]) != ")"; j++ {
		entry := strings.TrimSpace(lines[j])
		if entry == "" || strings.HasPrefix(entry, "//") {
			continue
		}

		v, ok := dirReplace(entry)
		if !ok {
			return nil, 0
		}

		entries = append(entries, v)
	}

	if len(entries) == 0 || j >= len(lines) {
		return nil, 0
	}

	return entries, j + 1
}

// dirReplace returns the module and directory of entry, a replace directive
// without its keyword, when it replaces a module by a directory.
func dirReplace(entry string) (declaration.Value, bool) {
	entry, _, _ = strings.Cut(entry, "//")

	from, to, ok := strings.Cut(entry, "=>")
	if !ok {
		return declaration.Value{}, false
	}

	fields := strings.Fields(to)
	if len(fields) != 1 || len(strings.Fields(from)) != 1 {
		return declaration.Value{}, false
	}

	dir := fields[0]
	if !modfile.IsDirectoryPath(dir) {
		return declaration.Value{}, false
	}

	return declaration.Value{Name: strings.TrimSpace(from), Content: dir}, true
}

// workspaceReplaces is the kind of WorkspaceReplaces.
var workspaceReplaces = &declaration.PartKind{
	Name: "WorkspaceReplaces",
	Mask: func(contents string, _ []string) (declaration.Masked, error) {
		return maskWorkspaceReplaces(contents)
	},
	Owns: "workspace replace",
}
