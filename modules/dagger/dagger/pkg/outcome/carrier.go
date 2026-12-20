// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package outcome

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"
	"github.com/vektah/gqlparser/v2/gqlerror"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
)

// Value is the name of the value a blocking outcome's error carries the run
// in, and Attribute the attribute a span carries a receipt in.
const (
	Value     = "invocation"
	Attribute = "invocation.receipt"
)

// tracer names the instrumentation that starts a receipt's span, by the
// package's own domain.
const tracer = "outcome"

// fewArtifacts is how many examined inputs a Receipt still lists by path.
// Exporters and trace stores cap an attribute's size, so a receipt of more
// lists only how many.
const fewArtifacts = 8

// Receipt is the small form of a run, for where size is capped, as a span's
// attribute is: the tool and how the run ended, its exit code when known, the
// counts examined and found, and the paths examined only when they are few.
type Receipt struct {
	Tool                string   `json:"tool"`
	Version             string   `json:"version,omitempty"`
	Outcome             string   `json:"outcome"`
	ExecutionSuccessful bool     `json:"executionSuccessful"`
	ExitCode            *int     `json:"exitCode,omitempty"`
	Examined            int      `json:"examined"`
	Results             int      `json:"results"`
	Artifacts           []string `json:"artifacts,omitempty"`
}

// Small returns run's small form.
func Small(run *sarif.Run) Receipt {
	r := Receipt{
		Tool:    toolName(run),
		Version: toolVersion(run),
		Outcome: Of(run).String(),
	}

	if run == nil {
		return r
	}

	if invocation := only(run); invocation != nil {
		r.ExecutionSuccessful = invocation.ExecutionSuccessful != nil &&
			*invocation.ExecutionSuccessful
		r.ExitCode = invocation.ExitCode
	}

	r.Examined, r.Results = len(run.Artifacts), len(run.Results)

	if len(run.Artifacts) <= fewArtifacts {
		for _, a := range run.Artifacts {
			if a != nil && a.Location != nil {
				r.Artifacts = append(r.Artifacts, text(a.Location.URI))
			}
		}

		slices.Sort(r.Artifacts)
	}

	return r
}

// Record sets run's small form on a span of its own under the span ctx
// carries, so a clean run, whose check returns no error to carry it, still
// leaves its receipt in the trace. A function's ctx carries the span of the
// call that runs it as a remote parent, whose attributes no process but the
// one that started it may set, so the receipt goes on a child named for the
// tool.
func Record(ctx context.Context, run *sarif.Run) {
	receipt, err := json.Marshal(Small(run))
	if err != nil {
		return
	}

	_, span := otel.Tracer(tracer).Start(ctx, name(run)+" receipt")
	span.SetAttributes(attribute.String(Attribute, string(receipt)))
	span.End()
}

// Error is the error of a run that did not end clean, as Err returns it. Its
// text names the tool and the outcome, and it wraps the GraphQL error the
// Dagger entrypoint reads a function error's values from, whose Value is the
// whole run, so a caller that sees the check fail reads how it ended, and
// what it examined and found, from the error itself.
type Error struct {
	message string
	carried *gqlerror.Error
}

func (e *Error) Error() string { return e.message }

// Unwrap returns the GraphQL error that carries the run.
func (e *Error) Unwrap() error { return e.carried }

// carrying returns an Error with message whose GraphQL error carries run as
// its Value, as JSON values: objects, lists, strings and numbers, so the
// entrypoint can shorten a long one, with the empty fields left out.
func carrying(run *sarif.Run, message string) *Error {
	var value any

	encoded, err := json.Marshal(run)
	if err == nil {
		err = json.Unmarshal(encoded, &value)
	}

	extensions := map[string]any{}
	if err == nil {
		extensions[Value] = pruned(value)
	}

	return &Error{
		message: message,
		carried: &gqlerror.Error{Message: message, Extensions: extensions},
	}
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
