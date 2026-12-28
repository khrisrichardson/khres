// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// helpFlag is the name of the flag kong gives every CLI.
const helpFlag = "help"

// argumentsTitle heads the positional arguments in a help, which look like
// commands.
const argumentsTitle = "Arguments:"

// A row is a line of a help that may name a command.
type row struct {
	Path []string // e.g. ["config", "show"]
	// Sure is whether it can be nothing else, as prose has no second column.
	Sure bool
}

// A command is what its own help says of a command.
type command struct {
	Path        []string
	Description string
	Flags       []flag
	Rows        []row // the rows that may name the commands it holds
	Group       bool  // whether it holds commands, and so does not run
}

// A flag is a flag as kong's help prints it.
type flag struct {
	Name    string
	Type    string // pflag's type word, or "" for a boolean
	Default string // as printed, or "" when kong prints none
	Usage   string
}

// rowLine matches a line indented as a command is, which begins with the
// command's name.
var rowLine = regexp.MustCompile(`^ {2}(\w.*)$`)

// columnGap parts the columns of a help.
var columnGap = regexp.MustCompile(` {2,}`)

// aliases match the other names of a command, which kong prints after its name.
var aliases = regexp.MustCompile(` \([^)]*\)`)

// commandWord matches a word of a command's name.
var commandWord = regexp.MustCompile(`^\w[\w.:-]*$`)

// rows returns the rows of help that may name a command: kong's compact list of
// them, which has a column of descriptions, or its usual one, which has each
// one's arguments, and its description on the next line.
//
// The title of a list is the CLI's to choose, so every line indented as a command
// is read but those that are positional arguments.
func rows(help string) []row {
	var (
		out   []row
		title string
	)

	for line := range strings.SplitSeq(help, "\n") {
		if line != "" && line[0] != ' ' {
			title = line
		}

		m := rowLine.FindStringSubmatch(line)
		if len(m) == 0 || title == argumentsTitle {
			continue
		}

		columns := columnGap.Split(strings.TrimSpace(m[1]), -1)

		if path := verbs(columns[0]); len(path) > 0 {
			sure := len(columns) > 1 || strings.HasSuffix(columns[0], " [flags]")
			out = append(out, row{Path: path, Sure: sure})
		}
	}

	return out
}

// verbs returns the words of a command's name that begin summary, without its
// aliases: "config show (cat) [<path>] [flags]" gives ["config", "show"].
func verbs(summary string) []string {
	var path []string

	for word := range strings.FieldsSeq(aliases.ReplaceAllString(summary, "")) {
		if !commandWord.MatchString(word) {
			break
		}

		path = append(path, word)
	}

	return path
}

// parseCommand reads help, printed for r, and reports whether it is that of the
// command r names, as its usage says. Kong prints another command's help, or
// none, for words that name none.
func parseCommand(r row, help string) (*command, bool) {
	first, rest, _ := strings.Cut(help, "\n")

	// The CLI's own name may differ from its binary's.
	summary, ok := strings.CutPrefix(first, "Usage: ")
	if !ok {
		return nil, false
	}

	_, summary, _ = strings.Cut(summary, " ")
	if strings.Join(verbs(summary), " ") != strings.Join(r.Path, " ") {
		return nil, false
	}

	return &command{
		Path:        r.Path,
		Description: description(rest),
		Flags:       parseFlags(rest),
		Rows:        rows(rest),
		Group:       strings.HasSuffix(strings.TrimSuffix(summary, " [flags]"), " <command>"),
	}, true
}

// description returns the first paragraph of a command's description, which begins
// after its usage and a blank line, as one line, or "" when it has none and a
// title and what it heads come there.
func description(rest string) string {
	block, _, _ := strings.Cut(strings.TrimPrefix(rest, "\n"), "\n\n")
	if strings.HasPrefix(block, " ") || strings.Contains(block, "\n ") {
		return ""
	}

	return oneLine(block)
}

// flagLine matches the first line of a flag: a shorthand or the space of one, the
// name, with the prefix [no-] or a slash and the name that negates it, the
// placeholder of the value it takes, and its usage in the next column. A quoted
// placeholder may have any number of spaces.
var flagLine = regexp.MustCompile(
	`^ {2}(?:-\S, | {4})?--(\[no-\])?(\w[\w.-]*)(?:/(\w[\w.-]*))?` +
		`(?:=("(?:[^"\\]|\\.)*"\S*|\S+(?: \S+)*))?(?: {2,}(.*))?$`)

// textLine matches a line indented less than a flag's usage that no flag begins,
// not even one whose name is a pattern, such as --last-***.
var textLine = regexp.MustCompile(`^ {1,6}[^ -]`)

// usageIndent is the least a usage's further lines are indented, which is more
// than any flag is.
const usageIndent = "       "

// parseFlags returns the flags help prints, under whatever titles.
//
// A line that follows other text, such as the rest of a command in an example, is
// no flag, whatever it begins with.
func parseFlags(help string) []flag {
	var (
		out  []flag
		on   bool // whether the last flag's usage may go on
		text bool // whether the line before is other text
	)

	for line := range strings.SplitSeq(help, "\n") {
		if m := flagLine.FindStringSubmatch(line); len(m) > 0 && !text {
			on, out = true, append(out, readFlag(m)...)

			continue
		}

		// A blank line may part a usage's paragraphs.
		if line != "" && !strings.HasPrefix(line, usageIndent) {
			on = false
		}

		text = textLine.MatchString(line)

		if on {
			out[len(out)-1].Usage = oneLine(out[len(out)-1].Usage + " " + line)
		}
	}

	return out
}

// readFlag returns the flags of m, a match of flagLine: one, after the one that
// negates it when there is one.
func readFlag(m []string) []flag {
	f := flag{Name: m[2], Usage: oneLine(m[5])}
	if m[4] != "" {
		f.Type, f.Default = value(m[4])
	}

	negated := m[3]
	if m[1] != "" {
		negated = "no-" + f.Name
	}

	if negated == "" {
		return []flag{f}
	}

	return []flag{{Name: negated, Usage: "Negates --" + f.Name + "."}, f}
}

// oneLine returns s with every run of white space as one space.
func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// listEnd matches what ends the placeholder of a flag that takes a list: the
// character that parts its elements, and an ellipsis.
var listEnd = regexp.MustCompile(`\S\.{3}$`)

// The type words of pflag this module writes.
const (
	typeInt     = "int"
	typeString  = "string"
	typeStrings = "strings"
)

// value returns the type of a flag that takes what placeholder stands for, as
// pflag's word for it, and its default, if placeholder is one: kong prints the
// default there, quoted when it is text, or else the type or a name for the value.
//
// Only what can be no name is taken for a default: quoted text, a number or a
// duration.
func value(placeholder string) (typeWord, printed string) {
	switch placeholder {
	case "INT", "INT-8", "INT-16", "INT-32", "INT-64",
		"UINT", "UINT-8", "UINT-16", "UINT-32", "UINT-64":
		return typeInt, ""
	}

	if listEnd.MatchString(placeholder) {
		return typeStrings, ""
	}

	if _, err := strconv.Unquote(placeholder); err == nil {
		return typeString, placeholder
	}

	if _, err := strconv.Atoi(placeholder); err == nil {
		return typeInt, placeholder
	}

	_, duration := time.ParseDuration(placeholder)
	_, number := strconv.ParseFloat(placeholder, 64)

	// ParseFloat reads names too, such as INF.
	if strings.ContainsAny(placeholder[:1], "0123456789.-+") && (duration == nil || number == nil) {
		return typeString, placeholder
	}

	return typeString, ""
}

// repeats matches a usage that says its flag may be given more than once.
var repeats = regexp.MustCompile(`(?i)\brepeatable\b`)

// pflag returns f as pflag prints it.
func (f *flag) pflag() string {
	typeWord := f.Type

	// Kong prints a flag that repeats, but whose values hold no list, as one that
	// takes a single value, so only its usage can say that it does.
	if f.Type == typeString && repeats.MatchString(f.Usage) {
		typeWord = typeStrings
	}

	line := "--" + f.Name
	if typeWord != "" {
		line += " " + typeWord
	}

	// A usage that states its default itself is left to say it.
	usage := f.Usage
	if f.Default != "" && !strings.Contains(usage, "(default ") {
		usage = strings.TrimSpace(usage + " (default " + f.Default + ")")
	}

	if usage == "" {
		return line
	}

	return line + "   " + usage
}
