// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/khrisrichardson/khres/toolchains/open-telemetry/opentelemetry-collector/pkg/traced"
)

// job is the job the tests name.
const job = "check"

// A file of spans gives its summary; a missing one, a summary of none.
func TestRun(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "spans.jsonl")

	const spans = `{"resourceSpans":[{"scopeSpans":[{"spans":[` +
		`{"spanId":"r","name":"dagger check","startTimeUnixNano":"0",` +
		`"endTimeUnixNano":"3000000000"}]}]}]}`
	if err := os.WriteFile(file, []byte(spans+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name, file string
		seconds    float64
	}{
		{"spans", file, 3},
		{"missing", filepath.Join(dir, "none.jsonl"), 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			if err := run([]string{"-job", job, tc.file}, &out); err != nil {
				t.Fatal(err)
			}

			var got traced.Summary
			if err := json.Unmarshal(out.Bytes(), &got); err != nil {
				t.Fatal(err)
			}

			if got.Job != job || got.Seconds != tc.seconds {
				t.Errorf("job, seconds = %q, %v, want %s, %v", got.Job, got.Seconds, job, tc.seconds)
			}
		})
	}
}

// A run without a job or a file is refused.
func TestRunUsage(t *testing.T) {
	for _, args := range [][]string{{"spans.jsonl"}, {"-job", job}} {
		if err := run(args, &bytes.Buffer{}); err == nil {
			t.Errorf("run(%q) succeeded", args)
		}
	}
}
