// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"

	"dagger/shellcheck-validate/internal/dagger/clients/shellcheck"
)

// The rules of what Suppressions finds.
const (
	ruleNamesNoRule   = "suppression-names-no-rule"
	ruleGivesNoReason = "suppression-gives-no-reason"
	ruleHidesNothing  = "suppression-hides-nothing"
)

// suppressionsProperty is the property of a run that holds how many directives
// of the script silence ShellCheck.
const suppressionsProperty = "suppressions"

const (
	// disableKey is the key of a directive that silences ShellCheck.
	disableKey = "disable="
	// unknownKey is a key ShellCheck does not know, in place of disableKey.
	unknownKey = "suppression="
	// unknownKeyCode is the code of ShellCheck's comment on a directive whose
	// key it does not know, https://www.shellcheck.net/wiki/SC1107.
	unknownKeyCode = 1107
)

// Suppressions fails when a ShellCheck directive has no rule, no reason or nothing to hide.
//
// A directive that silences ShellCheck, # shellcheck disable=, must name each
// rule it silences, not all of them or a range, say why after a # on its own
// line, and silence a finding ShellCheck would otherwise have. One that silences
// nothing hides the next problem at its place.
//
// ShellCheck itself says which lines are directives, so one quoted in a
// here-document is none, and what each hides: it checks the script again
// without each rule a directive names, and that rule must then find more. The
// same .shellcheckrc governs both, so a rule turned off there is not hidden
// here. A directive hides nothing too when a wider one covers it: ShellCheck
// applies one above the script's first command to the whole script, and one
// above a pipeline or a loop to all of it.
//
// Its receipt examines the script and finds each fault at its line, and its
// suppressions property is how many directives there are. A script with none
// passes, and one shfmt does not take for a script could not run, as Lint could
// not.
// +check
func (s *Script) Suppressions(ctx context.Context) error {
	version, err := shellcheck.New().Pinned(ctx)
	run := outcome.NewRun("shellcheck", version)

	if err == nil {
		err = s.examineSuppressions(ctx, run)
	}

	if err != nil {
		// A guard's error path is never a pass: what failed is why it could
		// not run, and the receipt says so.
		outcome.Failed(run, declaration.Explain(err))
	}

	outcome.Record(ctx, run)

	return outcome.Err(run)
}

// examineSuppressions fills run with the script and what is wrong with each
// directive that silences ShellCheck in it, and returns why it could not run,
// if it could not.
func (s *Script) examineSuppressions(ctx context.Context, run *sarif.Run) error {
	files, err := s.taken(ctx)
	if err != nil {
		return err
	}

	outcome.Reported(run, outcome.KindFile, files...)

	run.Results = []*sarif.Result{}
	count := 0

	for _, file := range files {
		contents, readErr := s.Source.File(file).Contents(ctx)
		if readErr != nil {
			return fmt.Errorf("read %s: %w", file, readErr)
		}

		found, findErr := directives(ctx, file, contents)
		if findErr != nil {
			return findErr
		}

		count += len(found)

		faults, judgeErr := s.judgeDirectives(ctx, file, contents, found)
		if judgeErr != nil {
			return judgeErr
		}

		run.Results = append(run.Results, faults...)
	}

	outcome.Property(run, suppressionsProperty, count)
	run.Invocations[0].WithExecutionSuccessful(true)

	return nil
}

// directives returns the directives of contents, the script at file, that
// silence ShellCheck, which ShellCheck finds: with a key it does not know in
// place of each, it comments on those it reads.
func directives(ctx context.Context, file, contents string) ([]directive, error) {
	written := candidates(contents)
	if len(written) == 0 {
		return nil, nil
	}

	probed := "/probe" + path.Ext(file)

	comments, err := commentsOn(ctx, shellcheck.New().Ctr().
		WithNewFile(probed, strings.ReplaceAll(contents, disableKey, unknownKey)),
		"--norc", probed)
	if err != nil {
		return nil, err
	}

	return readAsDirectives(written, comments), nil
}

// readAsDirectives returns those of written ShellCheck reads as directives: it
// comments, among comments, on the key of each that it does not know.
func readAsDirectives(written []directive, comments []comment) []directive {
	return slices.DeleteFunc(written, func(d directive) bool {
		return !slices.ContainsFunc(comments, func(c comment) bool {
			return c.Code == unknownKeyCode && c.Line == d.line
		})
	})
}

// judgeDirectives returns a result for each fault of found, the directives of
// contents, the script at file.
func (s *Script) judgeDirectives(
	ctx context.Context, file, contents string, found []directive,
) ([]*sarif.Result, error) {
	var results []*sarif.Result

	for _, d := range found {
		results = append(results, d.faults(file)...)
	}

	trials := trialsOf(contents, found)
	if len(trials) == 0 {
		return results, nil
	}

	// Beside the script, so the same .shellcheckrc governs each.
	source, files := s.Source, []string{file}

	for i, t := range trials {
		name := trialPath(file, i)
		files = append(files, name)
		source = source.WithNewFile(name, t.contents)
	}

	comments, err := commentsOn(ctx,
		shellcheck.New(shellcheck.ShellcheckOpts{Source: source}).Ctr(), files...)
	if err != nil {
		return nil, err
	}

	return append(results, hidingNothing(comments, files, trials)...), nil
}

// hidingNothing returns a result for each of trials whose rule finds no more, by
// comments, than it does in the script as written. files are the paths of what
// ShellCheck commented on: the script, then each trial, in order.
func hidingNothing(comments []comment, files []string, trials []trial) []*sarif.Result {
	var out []*sarif.Result

	script, tried := files[0], files[1:]

	for i, t := range trials {
		if counted(comments, tried[i], t.code) <= counted(comments, script, t.code) {
			out = append(out, fault(script, t.line, ruleHidesNothing, fmt.Sprintf(
				"SC%d finds nothing more without this directive, or a wider one covers it: "+
					"remove it", t.code)))
		}
	}

	return out
}

// trialPath returns the path of trial i of the script at file: beside it, and with
// its extension, by which ShellCheck tells the shell of a script that names none.
func trialPath(file string, i int) string {
	extension := path.Ext(file)

	return strings.TrimSuffix(file, extension) + "." + strconv.Itoa(i) + extension
}

// commentsOn returns ShellCheck's comments in ctr, run with args, however many
// there are.
func commentsOn(ctx context.Context, ctr *core.Container, args ...string) ([]comment, error) {
	ran := ctr.WithExec(append([]string{formatFlag}, args...),
		core.ContainerWithExecOpts{UseEntrypoint: true, Expect: core.ReturnTypeAny})

	code, err := ran.ExitCode(ctx)
	if err != nil {
		return nil, err
	}

	if code != 0 && code != findingsExitCode {
		stderr, _ := ran.Stderr(ctx)

		return nil, fmt.Errorf("shellcheck exited %d: %s", code, stderr)
	}

	stdout, err := ran.Stdout(ctx)
	if err != nil {
		return nil, err
	}

	return parse(stdout)
}

// counted returns how many of comments are of code in file.
func counted(comments []comment, file string, code int) int {
	n := 0

	for _, c := range comments {
		if c.File == file && c.Code == code {
			n++
		}
	}

	return n
}

// directive is one line of a script that silences ShellCheck.
type directive struct {
	// line is its number in the script.
	line int
	// rules are what it names, each as written: a rule, a range or all.
	rules []string
	// reason is what follows a # after its keys.
	reason string
}

// directiveLine matches a line ShellCheck may read as a directive: what is
// before its keys, its keys, and the comment after them.
var directiveLine = regexp.MustCompile(`^(\s*#\s*shellcheck\s+)([^#]*)(?:#(.*))?$`)

// disabled matches the key of a directive that silences ShellCheck, with what it
// names.
var disabled = regexp.MustCompile(disableKey + `(\S*)`)

// candidates returns each line of contents, a script, that is written as a
// directive that silences ShellCheck, whether or not ShellCheck reads it as one.
func candidates(contents string) []directive {
	var out []directive

	for i, line := range strings.Split(contents, "\n") {
		parts := directiveLine.FindStringSubmatch(line)
		if parts == nil {
			continue
		}

		d := directive{line: i + 1, reason: strings.TrimSpace(parts[3])}

		for _, named := range disabled.FindAllStringSubmatch(parts[2], -1) {
			d.rules = append(d.rules, strings.Split(strings.Trim(named[1], `"'`), ",")...)
		}

		if len(d.rules) > 0 {
			out = append(out, d)
		}
	}

	return out
}

// ruleCode returns the code of rule, as a directive names one, SC2086 or 2086,
// and whether it is one rule, not a range or all of them.
func ruleCode(rule string) (int, bool) {
	code, err := strconv.Atoi(strings.TrimPrefix(rule, "SC"))

	return code, err == nil
}

// faults returns a result for each fault d, a directive of file, shows as it is
// written: a name that is not one rule's, and no reason.
func (d directive) faults(file string) []*sarif.Result {
	var out []*sarif.Result

	for _, rule := range d.rules {
		if _, ok := ruleCode(rule); !ok {
			out = append(out, fault(file, d.line, ruleNamesNoRule, fmt.Sprintf(
				"disable=%s names no one rule: name each rule it silences", rule)))
		}
	}

	if d.reason == "" {
		out = append(out, fault(file, d.line, ruleGivesNoReason,
			"this directive gives no reason: add it after a # on the same line"))
	}

	return out
}

// fault returns the result of rule at line of file.
func fault(file string, line int, rule, message string) *sarif.Result {
	return sarif.NewRuleResult(rule).
		WithMessage(sarif.NewTextMessage(message)).
		AddLocation(sarif.NewLocationWithPhysicalLocation(sarif.NewPhysicalLocation().
			WithArtifactLocation(sarif.NewSimpleArtifactLocation(file)).
			WithRegion(sarif.NewRegion().WithStartLine(line))))
}

// trial is a script without one rule of one of its directives, which must then
// have more findings of that rule.
type trial struct {
	// line is the directive's, and code the rule's.
	line, code int
	contents   string
}

// trialsOf returns a trial for each rule found names, the directives of
// contents. Each line keeps its number.
func trialsOf(contents string, found []directive) []trial {
	lines := strings.Split(contents, "\n")

	var out []trial

	for _, d := range found {
		for i, rule := range d.rules {
			code, ok := ruleCode(rule)
			if !ok {
				continue
			}

			tried := slices.Clone(lines)
			tried[d.line-1] = without(lines[d.line-1], slices.Delete(slices.Clone(d.rules), i, i+1))
			out = append(out, trial{
				line: d.line, code: code, contents: strings.Join(tried, "\n"),
			})
		}
	}

	return out
}

// without returns line, a directive, silencing only rules. What it says besides,
// such as where a sourced file is, stays.
func without(line string, rules []string) string {
	parts := directiveLine.FindStringSubmatch(line)
	keys := strings.TrimSpace(disabled.ReplaceAllString(parts[2], ""))

	if len(rules) > 0 {
		keys = strings.TrimSpace(keys + " " + disableKey + strings.Join(rules, ","))
	}

	if keys == "" {
		// ShellCheck does not parse a directive with no key.
		return "#"
	}

	return parts[1] + keys
}
