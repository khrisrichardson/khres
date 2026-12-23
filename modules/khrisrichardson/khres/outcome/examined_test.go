// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package outcome

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"
	"github.com/vektah/gqlparser/v2/gqlerror"
)

// examinedRun returns a run of a tool that was handed a file and a
// directory and reported a Go package, and executed successfully.
func examinedRun() *sarif.Run {
	run := NewRun("tool", "1.0.0")
	run.Invocations[0].WithExecutionSuccessful(true)
	run.Results = []*sarif.Result{}

	Given(run, KindFile, "a.sh", "a.sh")
	Given(run, KindDirectory, "b")
	Reported(run, KindGoPackage, "example.com/b")

	return run
}

// decode returns the JSON object in s.
func decode(t *testing.T, s string) map[string]any {
	t.Helper()

	var v map[string]any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		t.Fatal(err)
	}

	return v
}

// loggedRun returns the one run of a log.
func loggedRun(t *testing.T, log map[string]any) map[string]any {
	t.Helper()

	runs, ok := log["runs"].([]any)
	if !ok || len(runs) != 1 {
		t.Fatalf("runs = %v, want one", log["runs"])
	}

	run, ok := runs[0].(map[string]any)
	if !ok {
		t.Fatalf("run = %v, want an object", runs[0])
	}

	return run
}

func TestLogSaysHowEachInputWasExamined(t *testing.T) {
	log, err := Log(examinedRun())
	if err != nil {
		t.Fatal(err)
	}

	run := loggedRun(t, decode(t, log))

	artifacts, _ := run["artifacts"].([]any)
	if len(artifacts) != 3 {
		t.Fatalf("artifacts = %v, want three", artifacts)
	}

	given, _ := artifacts[0].(map[string]any)
	reported, _ := artifacts[2].(map[string]any)

	want := any(map[string]any{Examined: ExaminedGiven})
	if got := given["properties"]; !reflect.DeepEqual(got, want) {
		t.Errorf("given properties = %v, want %v", got, want)
	}

	want = any([]any{targetRole})
	if got := given["roles"]; !reflect.DeepEqual(got, want) {
		t.Errorf("given roles = %v, want %v", got, want)
	}

	directory, _ := artifacts[1].(map[string]any)

	want = any([]any{directoryRole, targetRole})
	if got := directory["roles"]; !reflect.DeepEqual(got, want) {
		t.Errorf("directory roles = %v, want %v", got, want)
	}

	want = any(map[string]any{Examined: ExaminedReported, kindProperty: string(KindGoPackage)})
	if got := reported["properties"]; !reflect.DeepEqual(got, want) {
		t.Errorf("reported properties = %v, want %v", got, want)
	}

	if got, ok := reported["roles"]; ok {
		t.Errorf("reported roles = %v, want none", got)
	}
}

func TestLogOfACleanRun(t *testing.T) {
	log, err := Log(examinedRun())
	if err != nil {
		t.Fatal(err)
	}

	results, ok := loggedRun(t, decode(t, log))["results"].([]any)
	if !ok || len(results) != 0 {
		t.Errorf("results = %v, want an empty list", results)
	}
}

// TestLogIsWhatTheErrorCarries holds the log a caller asks for to the one on
// the error of the check that fails.
func TestLogIsWhatTheErrorCarries(t *testing.T) {
	found := examinedRun()
	found.Results = []*sarif.Result{sarif.NewRuleResult("SC1000").
		WithMessage(sarif.NewTextMessage("found"))}

	failed := examinedRun()
	Failed(failed, errors.New("no configuration"))

	for name, run := range map[string]*sarif.Run{
		"it found something": found, "it failed": failed, "it read nothing": NewRun("tool", "1.0.0"),
	} {
		t.Run(name, func(t *testing.T) {
			var carried *gqlerror.Error
			if !errors.As(Err(run), &carried) {
				t.Fatal("the error carries no log")
			}

			encoded, err := json.Marshal(carried.Extensions[Value])
			if err != nil {
				t.Fatal(err)
			}

			log, err := Log(run)
			if err != nil {
				t.Fatal(err)
			}

			if got, want := decode(t, log), decode(t, string(encoded)); !reflect.DeepEqual(got, want) {
				t.Errorf("log = %v, want %v", got, want)
			}
		})
	}
}
