// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package outcome

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"
	"github.com/vektah/gqlparser/v2/gqlerror"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

// carriedLog returns the SARIF log err carries as the value the Dagger
// entrypoint reads, encoded.
func carriedLog(t *testing.T, err error) []byte {
	t.Helper()

	var carried *gqlerror.Error
	if !errors.As(err, &carried) {
		t.Fatalf("%v carries no GraphQL error", err)
	}

	encoded, err := json.Marshal(carried.Extensions[Value])
	if err != nil {
		t.Fatal(err)
	}

	return encoded
}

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

		var log struct {
			Runs []json.RawMessage `json:"runs"`
		}
		if uerr := json.Unmarshal(carriedLog(t, err), &log); uerr != nil || len(log.Runs) != 1 {
			t.Fatalf("%s: the value is not a log of one run: %v", want, uerr)
		}

		encoded := log.Runs[0]

		var fields map[string]any
		if uerr := json.Unmarshal(encoded, &fields); uerr != nil {
			t.Fatal(uerr)
		}

		results, kept := fields["results"]
		delete(fields, "results")

		if !kept {
			t.Errorf("%s: the value drops its results, which say whether they were determined", want)
		}

		if (results == nil) != (run.Results == nil) {
			t.Errorf("%s: the value's results are %v, the run's %v", want, results, run.Results)
		}

		rest, merr := json.Marshal(fields)
		if merr != nil {
			t.Fatal(merr)
		}

		if strings.Contains(string(rest), "null") || strings.Contains(string(rest), "[]") {
			t.Errorf("%s: the value keeps unset fields: %s", want, rest)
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
		r.Examined != 2 || r.Results == nil || *r.Results != 0 || len(r.Artifacts) != 2 {
		t.Errorf("Small() = %+v", r)
	}

	for n := range fewArtifacts + 1 {
		run.AddDistinctArtifact(strconv.Itoa(n))
	}

	if r := Small(run); r.Artifacts != nil || r.Examined != len(run.Artifacts) {
		t.Errorf("Small() of %d artifacts = %+v, want the count alone", len(run.Artifacts), r)
	}
}

// Small of no run at all could not run.
func TestSmallNil(t *testing.T) {
	if r := Small(nil); r.Outcome != CouldNotRun.String() || r.ExecutionSuccessful {
		t.Errorf("Small(nil) = %+v, want could not run", r)
	}
}

// Small gives unparsed findings no count, since none was determined.
func TestSmallUnparsed(t *testing.T) {
	run := clean()
	Unparsed(run, "a finding")

	if r := Small(run); r.Outcome != Findings.String() || r.Results != nil {
		t.Errorf("Small() of unparsed findings = %+v, want findings with no count", r)
	}
}

// A receipt's line names the tool, the outcome, what it examined and found,
// and stays one line whatever its paths hold; a count that is unknown is said
// to be, never given as zero.
func TestReceiptString(t *testing.T) {
	const tool, version = "shfmt", "3.12.0"

	none, two := 0, 2

	for want, r := range map[string]Receipt{
		`shfmt 3.12.0: clean: examined 1 ["a.sh"], found 0`: {
			Tool: tool, Version: version, Outcome: Clean.String(), Examined: 1,
			Artifacts: []string{"a.sh"}, Results: &none,
		},
		`shfmt 3.12.0: findings: examined 90, found 2`: {
			Tool: tool, Version: version, Outcome: Findings.String(), Examined: 90, Results: &two,
		},
		`shfmt: could not run: examined 0, found an unknown number`: {
			Tool: tool, Outcome: CouldNotRun.String(),
		},
		`shfmt 3.12.0: clean: examined 1 ["a\nb"], found 0, notes ["version-unprobed"]`: {
			Tool: tool, Version: version, Outcome: Clean.String(), Examined: 1,
			Artifacts: []string{"a\nb"}, Results: &none, Notes: []string{unprobedID},
		},
	} {
		if got := r.String(); got != want {
			t.Errorf("String() = %s, want %s", got, want)
		}
	}
}

// Record prints the run's small form as one line, clean runs included.
func TestRecordPrints(t *testing.T) {
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}

	previous := os.Stdout

	t.Cleanup(func() { os.Stdout = previous })

	os.Stdout = write

	Record(t.Context(), clean())

	if err = write.Close(); err != nil {
		t.Fatal(err)
	}

	got, err := io.ReadAll(read)
	if err != nil {
		t.Fatal(err)
	}

	if want := "receipt: " + Small(clean()).String() + "\n"; string(got) != want {
		t.Errorf("Record printed %q, want %q", got, want)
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

// TestNothing checks that a run with nothing to examine could not run, saying
// it examined nothing, and carries its receipt.
func TestNothing(t *testing.T) {
	t.Parallel()

	err := Nothing(context.Background(), "markdownlint-cli2", "0.18.1")

	if _, ok := errors.AsType[*Error](err); !ok {
		t.Fatalf("Nothing = %v, want an *Error carrying the run", err)
	}

	want := "markdownlint-cli2 0.18.1: could not run: it examined nothing"
	if err.Error() != want {
		t.Errorf("Nothing = %q, want %q", err.Error(), want)
	}
}
