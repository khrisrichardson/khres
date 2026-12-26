// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/pelletier/go-toml/v2"
	"go.yaml.in/yaml/v3"
)

// The conditions of an exclusion rule, as golangci-lint's configuration names
// them.
const (
	conditionLinters    = "linters"
	conditionPath       = "path"
	conditionPathExcept = "path-except"
	conditionSource     = "source"
	conditionText       = "text"
)

// exclusionRule is a rule of a configuration's linters.exclusions.rules: it
// suppresses a finding that meets all of its conditions.
type exclusionRule struct {
	Linters    []string `json:"linters,omitempty"`
	Path       string   `json:"path,omitempty"`
	PathExcept string   `json:"path-except,omitempty"`
	Source     string   `json:"source,omitempty"`
	Text       string   `json:"text,omitempty"`
}

// String returns r as golangci-lint names it in its log: the String of
// excludeRule in its pkg/result/processors/exclusion_rules.go. A rule named
// otherwise is one its log does not account for, which tally refuses.
func (r *exclusionRule) String() string {
	var conditions []string

	for _, c := range []struct{ name, value string }{
		{"Text", r.Text},
		{"Source", r.Source},
		{"Path", r.Path},
		{"Path Except", r.PathExcept},
		{"Linters", strings.Join(r.Linters, ", ")},
	} {
		if c.value != "" {
			conditions = append(conditions, fmt.Sprintf("%s: %q", c.name, c.value))
		}
	}

	return strings.Join(conditions, ", ")
}

// exclusion is the least of a rule that can match nothing on its own: the rule
// for one of its linters and one alternative of its path.
type exclusion struct {
	exclusionRule

	// line is where the configuration states it, or 0 when that is not known.
	line int
}

// exclusionsOf returns the exclusions of contents, of the configuration
// config, in order, and the configuration golangci-lint counts them with, as
// JSON, which states each as a rule of its own. The two suppress the same
// findings. uncounted is how many entries it has that exclude by path alone,
// which are not rules and so are not among them.
func exclusionsOf(
	config string, contents []byte,
) (exclusions []exclusion, derived []byte, uncounted int, err error) {
	parsed := map[string]any{}

	err = decode(config, contents, &parsed)
	if err != nil {
		return nil, nil, 0, err
	}

	section := child(child(parsed, "linters"), "exclusions")
	rules, _ := section["rules"].([]any)
	lines := linesOf(config, contents)

	var stated []exclusionRule

	for i, rule := range rules {
		read, readErr := ruleOf(rule)
		if readErr != nil {
			return nil, nil, 0, fmt.Errorf("%s: exclusion rule %d: %w", config, i+1, readErr)
		}

		var at ruleLines
		if i < len(lines) {
			at = lines[i]
		}

		for _, e := range apart(&read, at) {
			exclusions = append(exclusions, e)
			stated = append(stated, e.exclusionRule)
		}
	}

	for _, kind := range []string{"paths", "paths-except"} {
		entries, _ := section[kind].([]any)
		uncounted += len(entries)
	}

	if section != nil {
		section["rules"] = stated
	}

	derived, err = json.Marshal(parsed)
	if err != nil {
		return nil, nil, 0, fmt.Errorf("write %s as JSON: %w", config, err)
	}

	return exclusions, derived, uncounted, nil
}

// child returns the table named key of parent, or nil when it has none.
func child(parent map[string]any, key string) map[string]any {
	table, _ := parent[key].(map[string]any)

	return table
}

// decode reads contents into v as the format config's extension names. JSON is
// read as the YAML it also is.
func decode(config string, contents []byte, v any) error {
	var err error

	switch extension := path.Ext(config); extension {
	case ".yml", ".yaml", ".json":
		err = yaml.Unmarshal(contents, v)
	case ".toml":
		err = toml.Unmarshal(contents, v)
	default:
		err = fmt.Errorf("this module reads YAML, JSON and TOML, not %s", extension)
	}

	if err != nil {
		return fmt.Errorf("read the configuration: %w", err)
	}

	return nil
}

// ruleOf returns rule, as a configuration's decoder gives it, or an error when
// it has a condition this module does not know, which it would otherwise drop
// and so count another rule in its place.
func ruleOf(rule any) (exclusionRule, error) {
	conditions, ok := rule.(map[string]any)
	if !ok {
		return exclusionRule{}, errors.New("it is no table of conditions")
	}

	var read exclusionRule

	for name, value := range conditions {
		text, isText := value.(string)

		switch name {
		case conditionLinters:
			linters, isList := value.([]any)
			isText = isList

			for _, l := range linters {
				linter, isName := l.(string)
				read.Linters = append(read.Linters, linter)
				isText = isText && isName
			}
		case conditionPath:
			read.Path = text
		case conditionPathExcept:
			read.PathExcept = text
		case conditionSource:
			read.Source = text
		case conditionText:
			read.Text = text
		default:
			return exclusionRule{}, fmt.Errorf("this module does not know its condition %s", name)
		}

		if !isText {
			return exclusionRule{}, fmt.Errorf("its condition %s has a value of another type", name)
		}
	}

	return read, nil
}

// ruleLines are the lines of a configuration that state a rule: where it
// starts, its path, and each of its linters.
type ruleLines struct {
	start, path int
	linters     []int
}

// linesOf returns the lines of each exclusion rule of contents, or none for a
// configuration in TOML, whose decoder tells no position.
func linesOf(config string, contents []byte) []ruleLines {
	var parsed struct {
		Linters struct {
			Exclusions struct {
				Rules []yaml.Node `yaml:"rules"`
			} `yaml:"exclusions"`
		} `yaml:"linters"`
	}

	if path.Ext(config) == ".toml" || yaml.Unmarshal(contents, &parsed) != nil {
		return nil
	}

	lines := make([]ruleLines, len(parsed.Linters.Exclusions.Rules))

	for i := range lines {
		rule := &parsed.Linters.Exclusions.Rules[i]
		lines[i].start = rule.Line

		// A mapping's content is its keys, each before its value.
		for pair := range slices.Chunk(rule.Content, 2) {
			switch pair[0].Value {
			case conditionPath:
				lines[i].path = pair[1].Line
			case conditionLinters:
				for _, linter := range pair[1].Content {
					lines[i].linters = append(lines[i].linters, linter.Line)
				}
			}
		}
	}

	return lines
}

// apart returns the exclusions rule is made of, one for each alternative of its
// path and each of its linters, at the line that states what sets it apart.
// Together they suppress what rule does. A path-except stays whole: excluding
// all but two paths is not excluding all but the one, or all but the other.
func apart(rule *exclusionRule, at ruleLines) []exclusion {
	paths := alternatives(rule.Path)

	linters := make([][]string, 0, max(1, len(rule.Linters)))
	for _, linter := range rule.Linters {
		linters = append(linters, []string{linter})
	}

	if len(linters) == 0 {
		linters = append(linters, nil)
	}

	exclusions := make([]exclusion, 0, len(paths)*len(linters))

	for _, pattern := range paths {
		for i, linter := range linters {
			e := exclusion{exclusionRule: *rule, line: at.start}
			e.Path, e.Linters = pattern, linter

			switch {
			case len(paths) > 1:
				e.line = at.path
			case len(linters) > 1 && i < len(at.linters):
				e.line = at.linters[i]
			}

			exclusions = append(exclusions, e)
		}
	}

	return exclusions
}

// alternatives returns the regular expressions pattern is a list of, such as
// ^a/b\.go$ and ^a/c\.go$ for ^a/(b|c)\.go$, which together match what it
// matches. It is a list where a group, or all of it, has alternatives that each
// name something: the group of (^|/)a says where a name starts, not which
// names.
func alternatives(pattern string) []string {
	// Flags hold beyond the alternative that sets them, and \Q quotes what
	// would otherwise be a group.
	if strings.Contains(pattern, "(?") || strings.Contains(pattern, `\Q`) {
		return []string{pattern}
	}

	return split(pattern)
}

// split is alternatives, of a pattern with no flags or quotes.
func split(pattern string) []string {
	groups, bars := outline(pattern)

	if parts, named := cut(pattern, bars); named {
		found := make([]string, 0, len(parts))
		for _, part := range parts {
			found = append(found, split(part)...)
		}

		return found
	} else if len(parts) > 1 {
		return []string{pattern}
	}

	for _, g := range groups {
		before, body, after := pattern[:g.open], pattern[g.open+1:g.end], pattern[g.end+1:]
		if after != "" && strings.ContainsRune("*+?{", rune(after[0])) {
			continue
		}

		_, inner := outline(body)

		parts, named := cut(body, inner)
		if !named {
			continue
		}

		var found []string
		for _, part := range parts {
			found = append(found, split(before+part+after)...)
		}

		return found
	}

	return []string{pattern}
}

// group is where a group of a regular expression opens and ends.
type group struct{ open, end int }

// outline returns the outermost groups of pattern, and where a | outside all of
// them separates its alternatives. An escape and a class hold neither.
func outline(pattern string) (groups []group, bars []int) {
	depth, open := 0, 0

	for i := 0; i < len(pattern); i++ {
		switch pattern[i] {
		case '\\':
			i++
		case '[':
			i = classEnd(pattern, i)
		case '(':
			if depth == 0 {
				open = i
			}

			depth++
		case ')':
			depth--

			if depth == 0 {
				groups = append(groups, group{open: open, end: i})
			}
		case '|':
			if depth == 0 {
				bars = append(bars, i)
			}
		}
	}

	return groups, bars
}

// classEnd returns where the class that opens at i of pattern ends: at the
// first ] that is neither its first character, nor escaped, nor the end of a
// named class such as [:alpha:].
func classEnd(pattern string, i int) int {
	i++

	if i < len(pattern) && pattern[i] == '^' {
		i++
	}

	for first := i; i < len(pattern); i++ {
		switch {
		case pattern[i] == '\\':
			i++
		case strings.HasPrefix(pattern[i:], "[:"):
			if end := strings.Index(pattern[i:], ":]"); end > 0 {
				i += end + 1
			}
		case pattern[i] == ']' && i > first:
			return i
		}
	}

	return i
}

// names matches an alternative that names something, rather than only saying
// where a name starts or ends.
var names = regexp.MustCompile(`[\p{L}\p{N}]`)

// cut returns the parts of pattern between bars, and whether there are several
// that each name something.
func cut(pattern string, bars []int) (parts []string, named bool) {
	from := 0

	for _, bar := range append(slices.Clone(bars), len(pattern)) {
		parts = append(parts, pattern[from:bar])
		from = bar + 1
	}

	return parts, len(parts) > 1 && !slices.ContainsFunc(parts, func(p string) bool {
		return !names.MatchString(p)
	})
}

// The lines golangci-lint logs its exclusion rules' counts in, with --verbose:
// the message of a line, quoted, and a rule's count and String in one.
var (
	logged  = regexp.MustCompile(`(?m)\bmsg=("(?:[^"\\]|\\.)*")`)
	skipped = regexp.MustCompile(`(?s)Skipped (\d+) issues by rules: \[(.*)\]$`)
)

// tally returns how many findings each of exclusions suppressed in the run of
// golangci-lint that logged log, by its String. An exclusion the log does not
// account for is an error: it may have suppressed any number.
func tally(log string, exclusions []exclusion) (map[string]int, error) {
	counts := map[string]int{}

	for _, line := range logged.FindAllStringSubmatch(log, -1) {
		message, err := strconv.Unquote(line[1])
		if err != nil {
			return nil, fmt.Errorf("read golangci-lint's log: %s: %w", line[1], err)
		}

		if counted := skipped.FindStringSubmatch(message); counted != nil {
			count, err := strconv.Atoi(counted[1])
			if err != nil {
				return nil, fmt.Errorf("read golangci-lint's log: %s: %w", message, err)
			}

			counts[counted[2]] = count
		}
	}

	for _, e := range exclusions {
		if _, ok := counts[e.String()]; !ok {
			return nil, fmt.Errorf("golangci-lint logged no count for the exclusion [%s]", &e.exclusionRule)
		}
	}

	return counts, nil
}

// unused returns those of exclusions that suppressed nothing in any run of
// tallies, in order. One stated again suppresses nothing the second time, since
// golangci-lint takes the first rule that matches.
func unused(exclusions []exclusion, tallies []map[string]int) []exclusion {
	var (
		found  []exclusion
		stated = map[string]bool{}
	)

	for _, e := range exclusions {
		name := e.String()
		used := !stated[name] && slices.ContainsFunc(tallies, func(counts map[string]int) bool {
			return counts[name] > 0
		})

		if !used {
			found = append(found, e)
		}

		stated[name] = true
	}

	return found
}
