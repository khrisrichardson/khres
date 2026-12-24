// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package outcome judges how a check ended from its receipt, a SARIF 2.1.0
// run, and carries the receipt to whoever reads the check's result.
//
// A check ends in one of three outcomes, and the run alone decides which:
// clean, a successful execution that examined at least one input and found
// nothing; findings, a successful execution with results; and could not run,
// anything else. A run that examined nothing, or whose tool names no version,
// could not run, since a pass from it would say nothing. Both findings and
// could not run block; only the run tells them apart.
//
// Results follow SARIF's own distinction (§3.14.23): an empty list says the
// tool found nothing, and none at all, null, says what it found could not be
// determined. So a clean run's results are an empty list, and a run without
// them could not run, unless Unparsed says its tool reported findings in
// output no parser reads: that run is findings whose count is unknown, never
// a count of lines, which is not one of findings.
//
// The receipt is SARIF's own run object, with one invocation: its tool's
// driver names the tool and its version, its invocation says whether it
// executed successfully, with what exit code and, when it did not, why, as a
// tool execution notification; its artifacts are the inputs it examined; and
// its results are what it found. Given and Reported list an input, and say
// whether the tool was only handed it or named it in its own output, since a
// list of what a tool was handed does not show that it read any of it.
//
// A first-party check, one that runs no tool but its own module's code, names
// itself as the driver, its module and function, and gives as its version the
// digest of its module's source as Dagger loaded it, which changes whenever
// the code that judges does. Its version is never waived, and never a build's
// "(devel)", which names nothing. Dagger tells a module pinned by a Git commit
// from a local load only by reading the whole checkout, so the digest serves
// both.
//
// A check returns Err, whose error carries the receipt for both blocking
// outcomes, as a SARIF 2.1.0 log of the one run, and calls Record, which leaves
// its small form in the trace, and prints it as one line, for a clean one too.
//
// A program reads the log from Dagger's API, as the value named Value of the
// error of a check that did not pass, and tells the two blocking outcomes apart
// by its invocation's executionSuccessful alone: true is findings, and false
// could not run. A failed check whose error holds no such value could not run
// either, since something stopped it before it judged.
//
// Two rules hold for every check that keeps a receipt:
//
//   - A guard's error path is never a pass. A check that cannot read what it
//     judges, as when its tool fails to start or its output does not parse,
//     ends could not run, never clean.
//   - The judge does not come from the judged change. What decides a check,
//     its permissions, allow lists and switches, is read from the protected
//     base, never from the tree it judges, which could grant itself.
package outcome

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"
)

// Outcome is how a check ended.
type Outcome int

// The three outcomes, worst first, so the zero value is could not run.
const (
	CouldNotRun Outcome = iota
	Findings
	Clean
)

func (o Outcome) String() string {
	switch o {
	case CouldNotRun:
		return "could not run"
	case Findings:
		return "findings"
	case Clean:
		return "clean"
	default:
		return fmt.Sprintf("Outcome(%d)", int(o))
	}
}

// NewRun returns the receipt of one run of the tool named name at version,
// with one invocation, which has not yet executed successfully, and results
// not yet determined: null, until the check sets them, an empty list when its
// tool found nothing.
func NewRun(name, version string) *sarif.Run {
	run := sarif.NewRun()
	run.Results = nil
	run.Tool = sarif.NewTool()
	run.Tool.Driver = sarif.NewToolComponent().WithName(name).WithVersion(version)
	run.Invocations = []*sarif.Invocation{sarif.NewInvocation().WithExecutionSuccessful(false)}

	return run
}

// Failed marks run's invocation as not executed successfully, with err as the
// reason, a tool execution notification, and drops any results, since a run
// that failed found nothing it can vouch for.
func Failed(run *sarif.Run, err error) {
	invocation := only(run)
	if invocation == nil {
		return
	}

	invocation.WithExecutionSuccessful(false).AddToolExecutionNotification(
		sarif.NewNotification().WithLevel("error").
			WithMessage(sarif.NewTextMessage(err.Error())))

	run.Results = nil
}

// unprobedID names the tool execution notification Unprobed leaves.
const unprobedID = "version-unprobed"

// Unprobed notes on run that its tool's version went unprobed: no command
// the check knows prints the release it names, so nothing showed the tool can
// start before it ran. The run is judged as it is otherwise; the note says
// that a status the tool shares with a failure to start, as Dagger reports
// one, could be either.
func Unprobed(run *sarif.Run) {
	invocation := only(run)
	if invocation == nil {
		return
	}

	invocation.AddToolExecutionNotification(sarif.NewNotification().WithLevel("note").
		WithDescriptor(sarif.NewReportingDescriptorReference().WithID(unprobedID)).
		WithMessage(sarif.NewTextMessage("version unprobed: no version command prints the release")))
}

// wolfiRevision matches the revision a Wolfi package's version ends in, -r
// and a number, which the program inside does not print.
var wolfiRevision = regexp.MustCompile(`-r\d+$`)

// Release returns the release a pinned version names as its program prints
// it: without a leading v, which tags carry and programs often drop, or a
// Wolfi package's revision.
func Release(version string) string {
	return strings.TrimPrefix(wolfiRevision.ReplaceAllString(version, ""), "v")
}

// unparsedID names the tool execution notification Unparsed leaves.
const unparsedID = "output-unparsed"

// Unparsed records that run's tool reported findings in output, which no
// parser reads, as a tool execution notification holding the output, and
// leaves its results null, since their count is unknown. The run is findings.
func Unparsed(run *sarif.Run, output string) {
	invocation := only(run)
	if invocation == nil {
		return
	}

	output = strings.TrimSpace(output)
	lines := len(strings.Split(output, "\n"))

	if output == "" {
		lines = 0
	}

	invocation.AddToolExecutionNotification(sarif.NewNotification().WithLevel("note").
		WithDescriptor(sarif.NewReportingDescriptorReference().WithID(unparsedID)).
		WithMessage(sarif.NewTextMessage(fmt.Sprintf("output unparsed: %d lines\n%s", lines, output))))

	run.Results = nil
}

// unparsedOutput returns the message of invocation's notification from Unparsed,
// and whether it has one.
func unparsedOutput(invocation *sarif.Invocation) (string, bool) {
	for _, n := range invocation.ToolExecutionNotifications {
		if n != nil && n.Descriptor != nil && text(n.Descriptor.ID) == unparsedID {
			message := ""
			if n.Message != nil {
				message = text(n.Message.Text)
			}

			return message, true
		}
	}

	return "", false
}

// Of returns how run ended.
func Of(run *sarif.Run) Outcome {
	outcome, _ := judge(run)

	return outcome
}

// Err returns nil when run ended clean, and otherwise an *Error naming the
// tool and the outcome, and the reason a run could not run or each result
// it found, which carries run.
func Err(run *sarif.Run) error {
	outcome, reason := judge(run)

	switch outcome {
	case Clean:
		return nil
	case Findings:
		if output, ok := unparsedOutput(only(run)); ok && run.Results == nil {
			return carrying(run, fmt.Sprintf("%s: %s: results unknown, %s", name(run), outcome,
				output))
		}

		return carrying(run, fmt.Sprintf("%s: %s: %d results%s", name(run), outcome,
			len(run.Results), listed(run.Results)))
	case CouldNotRun:
		return carrying(run, fmt.Sprintf("%s: %s: %s", name(run), outcome, reason))
	default:
		return carrying(run, fmt.Sprintf("%s: %s", name(run), outcome))
	}
}

// judge returns how run ended and, when it could not run, why.
func judge(run *sarif.Run) (outcome Outcome, reason string) {
	invocation := only(run)

	switch {
	case run == nil:
		return CouldNotRun, "there is no receipt"
	case strings.TrimSpace(toolName(run)) == "":
		return CouldNotRun, "the tool is unnamed"
	case strings.TrimSpace(toolVersion(run)) == "":
		return CouldNotRun, "the tool has no version" + unread(invocation)
	case invocation == nil:
		return CouldNotRun, fmt.Sprintf("it records %d invocations, not one", len(run.Invocations))
	case invocation.ExecutionSuccessful == nil || !*invocation.ExecutionSuccessful:
		return CouldNotRun, "the tool did not execute successfully" + why(invocation)
	case len(run.Results) > 0:
		return Findings, ""
	case run.Results == nil && hasUnparsed(invocation):
		return Findings, ""
	case len(run.Artifacts) == 0:
		return CouldNotRun, "it examined nothing"
	case run.Results == nil:
		return CouldNotRun, "it did not determine its results"
	default:
		return Clean, ""
	}
}

// unread returns what invocation, of a run with no version, says of why it did
// not execute, as why does, since what kept a version from being read is told
// nowhere else, or "" when it executed or there is none.
func unread(invocation *sarif.Invocation) string {
	if invocation == nil ||
		invocation.ExecutionSuccessful != nil && *invocation.ExecutionSuccessful {
		return ""
	}

	return why(invocation)
}

// hasUnparsed returns whether invocation has a notification from Unparsed.
func hasUnparsed(invocation *sarif.Invocation) bool {
	_, ok := unparsedOutput(invocation)

	return ok
}

// only returns run's one invocation, or nil when it has none or several.
func only(run *sarif.Run) *sarif.Invocation {
	if run == nil || len(run.Invocations) != 1 {
		return nil
	}

	return run.Invocations[0]
}

// driver returns the field of run's tool's driver that field picks, or ""
// when run names no driver or the field is unset.
func driver(run *sarif.Run, field func(*sarif.ToolComponent) *string) string {
	if run == nil || run.Tool == nil || run.Tool.Driver == nil {
		return ""
	}

	return text(field(run.Tool.Driver))
}

// toolName returns the name of run's tool, or "".
func toolName(run *sarif.Run) string {
	return driver(run, func(d *sarif.ToolComponent) *string { return d.Name })
}

// toolVersion returns the version of run's tool, or "".
func toolVersion(run *sarif.Run) string {
	return driver(run, func(d *sarif.ToolComponent) *string { return d.Version })
}

// unnamed stands for the name of a tool whose run gives none.
const unnamed = "unnamed tool"

// name returns the name of run's tool and its version, or unnamed.
func name(run *sarif.Run) string {
	n := toolName(run)
	if strings.TrimSpace(n) == "" {
		n = unnamed
	}

	if v := toolVersion(run); v != "" {
		n += " " + v
	}

	return n
}

// why returns invocation's exit code and the text of its tool execution
// notifications, each after a colon, or "" when it records neither.
func why(invocation *sarif.Invocation) string {
	var b strings.Builder
	if invocation.ExitCode != nil {
		fmt.Fprintf(&b, ": it exited %d", *invocation.ExitCode)
	}

	for _, n := range invocation.ToolExecutionNotifications {
		if n != nil && n.Message != nil && text(n.Message.Text) != "" {
			b.WriteString(": " + text(n.Message.Text))
		}
	}

	return b.String()
}

// listed returns each result on a line of its own, after a newline, as its
// first location, uri:line, then its rule and its message, each when given.
func listed(results []*sarif.Result) string {
	var b strings.Builder

	for _, r := range results {
		if r == nil {
			continue
		}

		b.WriteString("\n")

		if l := first(r); l != nil {
			b.WriteString(text(l.ArtifactLocation.URI) + ":")

			if l.Region != nil && l.Region.StartLine != nil {
				fmt.Fprintf(&b, "%d:", *l.Region.StartLine)
			}

			b.WriteString(" ")
		}

		if rule := text(r.RuleID); rule != "" {
			b.WriteString(rule + ": ")
		}

		if r.Message != nil {
			b.WriteString(text(r.Message.Text))
		}
	}

	return b.String()
}

// first returns the physical location of r's first location that names an
// artifact, or nil.
func first(r *sarif.Result) *sarif.PhysicalLocation {
	for _, l := range r.Locations {
		if l != nil && l.PhysicalLocation != nil && l.PhysicalLocation.ArtifactLocation != nil {
			return l.PhysicalLocation
		}
	}

	return nil
}

// text returns what s points to, or "".
func text(s *string) string {
	if s == nil {
		return ""
	}

	return *s
}
