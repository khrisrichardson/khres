// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package directive judges the directives that silence ShellCheck,
// # shellcheck disable=, in a script or in a file that holds scripts.
//
// Each must name the rules it silences, say why on its own line, and hide a
// finding. A temporary one, which says any of pending:, owner: or exp:, must say
// all three, and expires after its date. Whether a line is a directive, and
// whether it hides anything, is ShellCheck's to say, so a caller runs it on what
// this package writes: Probe and Probes, for the first, and Trials, for the
// second.
package directive

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The rules of what is wrong with a directive.
const (
	NamesNoRule   = "suppression-names-no-rule"
	GivesNoReason = "suppression-gives-no-reason"
	HidesNothing  = "suppression-hides-nothing"
	// PendingUnstated is a temporary directive that does not say what it waits
	// for, who removes it or by when.
	PendingUnstated = "suppression-pending-unstated"
	// Expired is a temporary directive past its date.
	Expired = "suppression-expired"
)

const (
	// disableKey is the key of a directive that silences ShellCheck.
	disableKey = "disable="
	// unknownKey is a key ShellCheck does not know, in place of disableKey.
	unknownKey = "suppression="
)

// UnknownKeyCode is the code of ShellCheck's comment on a directive whose key it
// does not know, https://www.shellcheck.net/wiki/SC1107.
const UnknownKeyCode = 1107

// Directive is one line that silences ShellCheck.
type Directive struct {
	// Line is its number in the file.
	Line int
	// Rules are what it names, each as written: a rule, a range or all.
	Rules []string
	// Reason is what follows a # after its keys.
	Reason string
}

// Comment is one comment of ShellCheck: its code, and the file and the line it
// is on.
type Comment struct {
	File       string
	Line, Code int
}

// Fault is what is wrong with the directive at Line, by Rule.
type Fault struct {
	Line          int
	Rule, Message string
}

// written matches a line ShellCheck may read as a directive: what is before its
// keys, its keys, and the comment after them.
var written = regexp.MustCompile(`^(\s*#\s*shellcheck\s+)([^#]*)(?:#(.*))?$`)

// disabled matches the key of a directive that silences ShellCheck, with what it
// names.
var disabled = regexp.MustCompile(disableKey + `(\S*)`)

// Written returns each line of contents that is written as a directive that
// silences ShellCheck, whether or not ShellCheck reads it as one: a line of a
// here-document looks the same.
func Written(contents string) []Directive {
	var out []Directive

	for i, line := range strings.Split(contents, "\n") {
		parts := written.FindStringSubmatch(line)
		if parts == nil {
			continue
		}

		d := Directive{Line: i + 1, Reason: strings.TrimSpace(parts[3])}

		for _, named := range disabled.FindAllStringSubmatch(parts[2], -1) {
			d.Rules = append(d.Rules, strings.Split(strings.Trim(named[1], `"'`), ",")...)
		}

		if len(d.Rules) > 0 {
			out = append(out, d)
		}
	}

	return out
}

// Probe returns contents with a key ShellCheck does not know in place of each
// that silences it. ShellCheck comments, by UnknownKeyCode, on those it reads.
func Probe(contents string) string {
	return strings.ReplaceAll(contents, disableKey, unknownKey)
}

// Read returns those of directives that ShellCheck reads as such, by comments,
// its comments on a script's Probe, each at its line of the script.
func Read(directives []Directive, comments []Comment) []Directive {
	return slices.DeleteFunc(slices.Clone(directives), func(d Directive) bool {
		return !slices.ContainsFunc(comments, func(c Comment) bool {
			return c.Code == UnknownKeyCode && c.Line == d.Line
		})
	})
}

// Probes returns the Probe of contents for each of directives, in which that one
// alone is as contents has it. It is for a file that holds scripts, where a
// comment's line is not the file's: ReadAmong tells by how many there are.
func Probes(contents string, directives []Directive) []string {
	lines := strings.Split(contents, "\n")
	probed := strings.Split(Probe(contents), "\n")
	out := make([]string, len(directives))

	for i, d := range directives {
		one := slices.Clone(probed)
		one[d.Line-1] = lines[d.Line-1]
		out[i] = strings.Join(one, "\n")
	}

	return out
}

// ReadAmong returns those of directives that ShellCheck reads as such, by
// comments, its comments on the file's Probe, at the path probe, and on each of
// its Probes, at the paths probes: it has more on the Probe than on the one that
// leaves a directive it reads as it was.
func ReadAmong(
	directives []Directive, comments []Comment, probe string, probes []string,
) []Directive {
	var out []Directive

	for i, d := range directives {
		if counted(comments, probe, UnknownKeyCode) > counted(comments, probes[i], UnknownKeyCode) {
			out = append(out, d)
		}
	}

	return out
}

// code returns the code of rule, as a directive names one, SC2086 or 2086, and
// whether it is one rule, not a range or all of them.
func code(rule string) (int, bool) {
	n, err := strconv.Atoi(strings.TrimPrefix(rule, "SC"))

	return n, err == nil
}

// Faults returns each fault d shows as it is written, on today: a name that is
// not one rule's, no reason, and a temporary one past its date or that lacks what
// it must say. It cannot tell that a reason with none of that is of a temporary
// one.
func (d Directive) Faults(today time.Time) []Fault {
	var out []Fault

	for _, rule := range d.Rules {
		if _, ok := code(rule); !ok {
			out = append(out, Fault{d.Line, NamesNoRule, fmt.Sprintf(
				"disable=%s names no one rule: name each rule it silences", rule)})
		}
	}

	if d.Reason == "" {
		out = append(out, Fault{
			d.Line, GivesNoReason,
			"this directive gives no reason: add it after a # on the same line",
		})
	}

	if rule, message, faulty := pendingFault(d.Reason, today); faulty {
		out = append(out, Fault{d.Line, rule, message})
	}

	return out
}

// Trial is a file without one rule of one of its directives, of which ShellCheck
// must then have more findings.
type Trial struct {
	// Line is the directive's, and Code the rule's.
	Line, Code int
	// Contents is the file's, each line with the number it had.
	Contents string
}

// Trials returns a trial for each rule that directives, those of contents, name.
func Trials(contents string, directives []Directive) []Trial {
	lines := strings.Split(contents, "\n")

	var out []Trial

	for _, d := range directives {
		for i, rule := range d.Rules {
			n, ok := code(rule)
			if !ok {
				continue
			}

			tried := slices.Clone(lines)
			tried[d.Line-1] = without(lines[d.Line-1], slices.Delete(slices.Clone(d.Rules), i, i+1))
			out = append(out, Trial{Line: d.Line, Code: n, Contents: strings.Join(tried, "\n")})
		}
	}

	return out
}

// without returns line, a directive, silencing only rules. What it says besides,
// such as where a sourced file is, stays.
func without(line string, rules []string) string {
	parts := written.FindStringSubmatch(line)
	keys := strings.TrimSpace(disabled.ReplaceAllString(parts[2], ""))

	if len(rules) > 0 {
		keys = strings.TrimSpace(keys + " " + disableKey + strings.Join(rules, ","))
	}

	if keys == "" {
		// ShellCheck does not parse a directive with no key. The indent stays,
		// which a file that holds the script may read.
		return parts[1][:strings.Index(parts[1], "#")+1]
	}

	return parts[1] + keys
}

// Beside returns the path of copy i of the file at file: beside it, and with its
// extension, by which ShellCheck tells the shell of a script that names none.
func Beside(file string, i int) string {
	extension := path.Ext(file)

	return strings.TrimSuffix(file, extension) + "." + strconv.Itoa(i) + extension
}

// Idle returns a fault for each of trials whose rule has no more findings, by
// comments, than it has in the file as written, at the path file. tried are the
// paths of the trials, in order.
func Idle(comments []Comment, file string, tried []string, trials []Trial) []Fault {
	var out []Fault

	for i, t := range trials {
		if counted(comments, tried[i], t.Code) <= counted(comments, file, t.Code) {
			out = append(out, Fault{t.Line, HidesNothing, fmt.Sprintf(
				"SC%d finds nothing more without this directive, or a wider one covers it: "+
					"remove it", t.Code)})
		}
	}

	return out
}

// counted returns how many of comments are of code in file.
func counted(comments []Comment, file string, code int) int {
	n := 0

	for _, c := range comments {
		if c.File == file && c.Code == code {
			n++
		}
	}

	return n
}
