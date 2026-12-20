// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package outcome

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"
	"github.com/vektah/gqlparser/v2/gqlerror"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

// A blocking outcome's error carries the whole run as the value the Dagger
// entrypoint reads, through any wrapping, without the fields it leaves unset,
// and names the outcome it carries.
func TestErrCarriesTheRun(t *testing.T) {
	missing := clean()
	Failed(missing, errors.New("exec failed"))

	for want, run := range map[Outcome]*sarif.Run{
		Findings: clean().AddResult(planted()), CouldNotRun: missing,
	} {
		err := fmt.Errorf("lint: %w", Err(run))

		var carried *gqlerror.Error
		if !errors.As(err, &carried) {
			t.Fatalf("%s: %v carries no GraphQL error", want, err)
		}

		encoded, merr := json.Marshal(carried.Extensions[Value])
		if merr != nil {
			t.Fatal(merr)
		}

		if strings.Contains(string(encoded), "null") || strings.Contains(string(encoded), "[]") {
			t.Errorf("%s: the value keeps unset fields: %s", want, encoded)
		}

		var got sarif.Run
		if uerr := json.Unmarshal(encoded, &got); uerr != nil {
			t.Fatalf("%s: the value is not a SARIF run: %v", want, uerr)
		}

		if Of(&got) != want || !strings.Contains(err.Error(), want.String()) {
			t.Errorf("%s: the value's outcome is %s, the error %q", want, Of(&got), err)
		}

		if carried.Message != Err(run).Error() {
			t.Errorf("%s: the GraphQL message %q is not the error's %q", want, carried.Message,
				Err(run))
		}
	}
}

// A run's small form keeps the counts, and the paths only when they are few.
func TestSmall(t *testing.T) {
	run := clean()

	r := Small(run)
	if r.Tool != "golangci-lint" || r.Version != "2.15.0" || r.Outcome != Clean.String() ||
		!r.ExecutionSuccessful || r.ExitCode == nil || *r.ExitCode != 0 ||
		r.Examined != 2 || r.Results != 0 || len(r.Artifacts) != 2 {
		t.Errorf("Small() = %+v", r)
	}

	for n := range fewArtifacts + 1 {
		run.AddDistinctArtifact(strconv.Itoa(n))
	}

	if r := Small(run); r.Artifacts != nil || r.Examined != len(run.Artifacts) {
		t.Errorf("Small() of %d artifacts = %+v, want the count alone", len(run.Artifacts), r)
	}

	if r := Small(nil); r.Outcome != CouldNotRun.String() || r.ExecutionSuccessful {
		t.Errorf("Small(nil) = %+v, want could not run", r)
	}
}

// Record leaves the run's small form on a span, clean runs included.
func TestRecord(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))

	previous := otel.GetTracerProvider()

	t.Cleanup(func() { otel.SetTracerProvider(previous) })

	otel.SetTracerProvider(provider)

	Record(t.Context(), clean())

	spans := recorder.Ended()
	if len(spans) != 1 {
		t.Fatalf("Record ended %d spans, want 1", len(spans))
	}

	var got Receipt

	for _, kv := range spans[0].Attributes() {
		if string(kv.Key) == Attribute {
			if err := json.Unmarshal([]byte(kv.Value.AsString()), &got); err != nil {
				t.Fatal(err)
			}
		}
	}

	if got.Outcome != Clean.String() || got.Examined != 2 {
		t.Errorf("the span's receipt is %+v, want a clean run of 2 inputs", got)
	}
}
