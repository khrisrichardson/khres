// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package outcome

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"
	"github.com/vektah/gqlparser/v2/gqlerror"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
)

// Value is the name of the value a blocking outcome's error carries the run's
// SARIF log in, and Attribute the attribute a span carries a receipt in.
const (
	Value     = "sarif"
	Attribute = "invocation.receipt"
)

// tracer names the instrumentation that starts a receipt's span, by the
// package's own domain.
const tracer = "outcome"

// linePrefix starts the line Record prints.
const linePrefix = "receipt: "

// fewArtifacts is how many inputs a Receipt still lists by path.
// Exporters and trace stores cap an attribute's size, so a receipt of more
// lists only how many.
const fewArtifacts = 8

// noteLength is how many characters a Receipt keeps of a note's text, for the
// same reason.
const noteLength = 240

// Receipt is the small form of a run, for where size is capped, as a span's
// attribute is: the tool and how the run ended, its exit code when known, the
// counts of its inputs and of what it found, and the inputs' paths only when
// they are few.
//
// Examined counts the inputs the run reports, with their paths in Artifacts, and
// Given those its tool was only handed, with theirs in GivenArtifacts. Any other
// artifact was within the tool's reach, and counts in neither. Examined is absent
// when the run lists inputs and reports none, since how many its tool examined is
// then unknown; zero says there was nothing to examine. Neither count decides the
// outcome: a run that lists an input of any of the three examined something.
//
// Results is absent when the count is unknown, as when the run's results are
// null: not zero, which says it found nothing. Notes are the IDs of the
// notifications the run carries, such as a version that went unprobed, which
// a clean run says nowhere else, and NoteTexts what each of them says, in the
// same order, cut to noteLength characters.
type Receipt struct {
	Tool                string   `json:"tool"`
	Version             string   `json:"version,omitempty"`
	Outcome             string   `json:"outcome"`
	ExecutionSuccessful bool     `json:"executionSuccessful"`
	ExitCode            *int     `json:"exitCode,omitempty"`
	Examined            *int     `json:"examined,omitempty"`
	Given               int      `json:"given,omitempty"`
	Results             *int     `json:"results,omitempty"`
	Artifacts           []string `json:"artifacts,omitempty"`
	GivenArtifacts      []string `json:"givenArtifacts,omitempty"`
	Notes               []string `json:"notes,omitempty"`
	NoteTexts           []string `json:"noteTexts,omitempty"`
}

// Small returns run's small form.
func Small(run *sarif.Run) Receipt {
	r := Receipt{
		Tool:    toolName(run),
		Version: toolVersion(run),
		Outcome: Of(run).String(),
		// Said of the run as stated says it, so it agrees with the outcome.
		ExecutionSuccessful: Of(run) != CouldNotRun,
	}

	if run == nil {
		return r
	}

	if invocation := only(run); invocation != nil {
		r.ExitCode = invocation.ExitCode

		for _, n := range invocation.ToolExecutionNotifications {
			if n != nil && n.Descriptor != nil {
				r.Notes = append(r.Notes, text(n.Descriptor.ID))
				r.NoteTexts = append(r.NoteTexts, shortened(n.Message))
			}
		}
	}

	reported, given := marked(run, ExaminedReported), marked(run, ExaminedGiven)
	r.Given = len(given)

	if examined := len(reported); examined > 0 || len(run.Artifacts) == 0 {
		r.Examined = &examined
	}

	if len(reported)+len(given) <= fewArtifacts {
		r.Artifacts, r.GivenArtifacts = reported, given
	}

	if run.Results != nil {
		results := len(run.Results)
		r.Results = &results
	}

	return r
}

// shortened returns m's text, cut to noteLength characters, the last of them an
// ellipsis when there was more.
func shortened(m *sarif.Message) string {
	if m == nil {
		return ""
	}

	said := []rune(text(m.Text))
	if len(said) <= noteLength {
		return string(said)
	}

	return string(said[:noteLength-1]) + "…"
}

// marked returns the paths of run's artifacts whose Examined property is how,
// sorted.
func marked(run *sarif.Run, how string) []string {
	var paths []string

	for _, a := range run.Artifacts {
		if a != nil && a.Properties != nil && a.Properties.Properties[Examined] == how &&
			a.Location != nil {
			paths = append(paths, text(a.Location.URI))
		}
	}

	slices.Sort(paths)

	return paths
}

// String returns r on one line, for a log: the tool and its version, how the
// run ended, how many inputs it examined and how many its tool was given, with
// their paths when r lists them, and how many results it found. It says a count
// is unknown rather than give it as zero. It ends with the run's notes, each
// with what it says. Paths and notes are quoted, so one that holds a newline
// can't start a line of its own.
func (r Receipt) String() string {
	var b strings.Builder

	b.WriteString(r.Tool)

	if r.Version != "" {
		b.WriteString(" " + r.Version)
	}

	fmt.Fprintf(&b, ": %s: %s", r.Outcome, inputs(&r))

	if r.Results != nil {
		fmt.Fprintf(&b, ", found %d", *r.Results)
	} else {
		b.WriteString(", found an unknown number")
	}

	if len(r.Notes) > 0 {
		b.WriteString(", notes " + noted(&r))
	}

	return b.String()
}

// noted returns r's notes, each with its text when it has one.
func noted(r *Receipt) string {
	notes := make([]string, 0, len(r.Notes))

	for i, id := range r.Notes {
		note := strconv.Quote(id)
		if i < len(r.NoteTexts) && r.NoteTexts[i] != "" {
			note += ": " + strconv.Quote(r.NoteTexts[i])
		}

		notes = append(notes, note)
	}

	return "[" + strings.Join(notes, ", ") + "]"
}

// inputs says how many inputs r's run examined and how many its tool was given.
func inputs(r *Receipt) string {
	var counts []string

	if r.Examined != nil {
		counts = append(counts, counted("examined", *r.Examined, r.Artifacts))
	}

	if r.Given > 0 {
		counts = append(counts, counted("given", r.Given, r.GivenArtifacts))
	}

	if len(counts) == 0 {
		return "examined an unknown number"
	}

	return strings.Join(counts, ", ")
}

// counted returns what happened to n inputs, with their paths when it has them.
func counted(what string, n int, paths []string) string {
	if len(paths) == 0 {
		return fmt.Sprintf("%s %d", what, n)
	}

	return fmt.Sprintf("%s %d %q", what, n, paths)
}

// Record sets run's small form on a span of its own under the span ctx
// carries, so a clean run, whose check returns no error to carry it, still
// leaves its receipt in the trace. A function's ctx carries the span of the
// call that runs it as a remote parent, whose attributes no process but the
// one that started it may set, so the receipt goes on a child named for the
// tool.
//
// It prints the small form too, as one line that starts with linePrefix, so a
// clean run says what it examined wherever the check runs, with no trace store
// to read the span from. It prints to standard output, since the dispatcher of
// a Dagger function reports the function's error on standard error.
//
// With a ctx of Capture's, it gives run to that and leaves nothing.
func Record(ctx context.Context, run *sarif.Run) {
	if to, ok := ctx.Value(captured{}).(func(*sarif.Run)); ok {
		to(run)

		return
	}

	small := Small(run)

	// A line that cannot be written changes nothing about how the run ended.
	_, _ = fmt.Fprintln(os.Stdout, linePrefix+small.String())

	receipt, err := json.Marshal(small)
	if err != nil {
		return
	}

	_, span := otel.Tracer(tracer).Start(ctx, name(run)+" receipt")
	span.SetAttributes(attribute.String(Attribute, string(receipt)))
	span.End()
}

// captured is the key of the function Capture leaves in a context.
type captured struct{}

// Capture returns ctx for a run whose receipt Record is to give to, and to leave
// nowhere: that of a check run on a planted input, whose findings are none of the
// workspace's.
func Capture(ctx context.Context, to func(*sarif.Run)) context.Context {
	return context.WithValue(ctx, captured{}, to)
}

// Error is the error of a run that did not end clean, as Err returns it. Its
// text names the tool and the outcome, and it wraps the GraphQL error the
// Dagger entrypoint reads a function error's values from, whose Value is the
// SARIF log of the whole run, so a caller that sees the check fail reads how it
// ended, and what it examined and found, from the error itself.
type Error struct {
	message string
	carried *gqlerror.Error
}

func (e *Error) Error() string { return e.message }

// Unwrap returns the GraphQL error that carries the run's log.
func (e *Error) Unwrap() error { return e.carried }

// stated returns run with its outcome where a reader of SARIF looks for it: a
// run that could not run has one invocation that did not execute successfully,
// with why. One that is judged could not run for another reason, such as
// examining nothing, may say it executed successfully, and a receipt may lack
// its invocation or be missing. One that names no tool is no SARIF run, so a new
// one says so in its place. It leaves run itself as it is.
func stated(run *sarif.Run) *sarif.Run {
	outcome, reason := judge(run)
	if outcome != CouldNotRun {
		return run
	}

	invocation := only(run)
	if invocation != nil && invocation.ExecutionSuccessful != nil &&
		!*invocation.ExecutionSuccessful && toolName(run) != "" {
		return run
	}

	said := NewRun(unnamed, toolVersion(run))
	if toolName(run) != "" {
		copied := *run
		said = &copied
	}

	failed := sarif.NewInvocation()

	if invocation != nil {
		copied := *invocation
		failed = &copied
		failed.ToolExecutionNotifications = slices.Clone(invocation.ToolExecutionNotifications)
	}

	said.Invocations = []*sarif.Invocation{failed.WithExecutionSuccessful(false).
		AddToolExecutionNotification(sarif.NewNotification().WithLevel("error").
			WithMessage(sarif.NewTextMessage(reason)))}

	return said
}

// carrying returns an Error with message whose GraphQL error carries, as its
// Value, the log of run, as JSON values: objects, lists, strings and numbers,
// so the entrypoint can shorten a long one.
func carrying(run *sarif.Run, message string) *Error {
	extensions := map[string]any{}

	if log, err := logged(run); err == nil {
		extensions[Value] = log
	}

	return &Error{
		message: message,
		carried: &gqlerror.Error{Message: message, Extensions: extensions},
	}
}

// Log returns the SARIF 2.1.0 log of run, however it ended, as JSON: what the
// error of a blocking outcome carries, and for a clean run the same. A module
// returns it from a function beside its check, since a check that passes
// returns nothing.
func Log(run *sarif.Run) (string, error) {
	log, err := logged(run)
	if err != nil {
		return "", err
	}

	encoded, err := json.MarshalIndent(log, "", "  ")
	if err != nil {
		return "", fmt.Errorf("encode the log: %w", err)
	}

	return string(encoded) + "\n", nil
}

// logged returns a SARIF log of run as stated gives it, as JSON values, with
// the empty fields left out.
func logged(run *sarif.Run) (map[string]any, error) {
	run = stated(run)

	encoded, err := json.Marshal(run)
	if err != nil {
		return nil, fmt.Errorf("encode the run: %w", err)
	}

	var decoded map[string]any
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		return nil, fmt.Errorf("read the run back: %w", err)
	}

	carried, _ := pruned(decoded).(map[string]any)
	if carried == nil {
		carried = map[string]any{}
	}

	// Results keep SARIF's distinction, an empty list from null, which pruning
	// would erase.
	switch results := carried["results"]; {
	case run.Results == nil:
		carried["results"] = nil
	case results == nil:
		carried["results"] = []any{}
	}

	log := sarif.NewReport()

	return map[string]any{
		"$schema": log.Schema, "version": log.Version, "runs": []any{carried},
	}, nil
}

// pruned returns v, a decoded JSON value, without the nulls, empty strings,
// empty lists and empty objects it holds, which a SARIF type marshals for
// fields it leaves unset. It keeps every bool, false too, since
// executionSuccessful false is the point of a run that could not run. It
// returns nil when nothing is left.
func pruned(v any) any {
	switch v := v.(type) {
	case map[string]any:
		out := map[string]any{}

		for k, e := range v {
			if e = pruned(e); e != nil {
				out[k] = e
			}
		}

		if len(out) == 0 {
			return nil
		}

		return out
	case []any:
		var out []any

		for _, e := range v {
			if e = pruned(e); e != nil {
				out = append(out, e)
			}
		}

		if len(out) == 0 {
			return nil
		}

		return out
	case string:
		if v == "" {
			return nil
		}

		return v
	default:
		return v
	}
}
