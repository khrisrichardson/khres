// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package invocation

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// clean is a receipt of a clean run, which each test changes one field of.
func clean() Invocation {
	return Invocation{
		Tool:                Tool{Driver: ToolComponent{Name: "golangci-lint", Version: "2.15.0"}},
		ExecutionSuccessful: true,
		Properties:          Properties{Examined: 2},
		Artifacts: []Artifact{
			{Location: ArtifactLocation{URI: "pkg/a.go"}},
			{Location: ArtifactLocation{URI: "pkg/b.go"}},
		},
	}
}

// planted is a result the tool must report.
var planted = Result{
	RuleID:  "nilerr",
	Message: Message{Text: "error is not nil but it returns nil"},
	Locations: []Location{{PhysicalLocation: PhysicalLocation{
		ArtifactLocation: ArtifactLocation{URI: "pkg/a.go"},
		Region:           Region{StartLine: 12},
	}}},
}

func TestOutcome(t *testing.T) {
	for name, test := range map[string]struct {
		change func(*Invocation)
		want   Outcome
	}{
		"clean": {change: func(*Invocation) {}, want: Clean},
		"clean without paths": {
			change: func(i *Invocation) { i.Artifacts = nil },
			want:   Clean,
		},
		"planted result": {
			change: func(i *Invocation) { i.Results = []Result{planted} },
			want:   Findings,
		},
		"planted result with no location": {
			change: func(i *Invocation) { i.Results = []Result{{Message: Message{Text: "x"}}} },
			want:   Findings,
		},
		"no tool version": {
			change: func(i *Invocation) { i.Tool.Driver.Version = "" },
			want:   CouldNotRun,
		},
		"no tool name": {
			change: func(i *Invocation) { i.Tool.Driver.Name = " " },
			want:   CouldNotRun,
		},
		"no tool": {
			change: func(i *Invocation) { i.Tool = Tool{} },
			want:   CouldNotRun,
		},
		"not executed": {
			change: func(i *Invocation) { i.ExecutionSuccessful = false },
			want:   CouldNotRun,
		},
		"not executed with results": {
			change: func(i *Invocation) {
				i.ExecutionSuccessful = false
				i.Results = []Result{planted}
			},
			want: CouldNotRun,
		},
		"examined nothing": {
			change: func(i *Invocation) {
				i.Properties.Examined = 0
				i.Artifacts = nil
			},
			want: CouldNotRun,
		},
		"more paths than examined": {
			change: func(i *Invocation) { i.Properties.Examined = 1 },
			want:   CouldNotRun,
		},
		"negative count": {
			change: func(i *Invocation) {
				i.Properties.Examined = -1
				i.Artifacts = nil
			},
			want: CouldNotRun,
		},
		"zero value": {
			change: func(i *Invocation) { *i = Invocation{} },
			want:   CouldNotRun,
		},
	} {
		i := clean()
		test.change(&i)

		if got := i.Outcome(); got != test.want {
			t.Errorf("%s: Outcome() = %s, want %s", name, got, test.want)
		}

		err := i.Err()
		if (err == nil) != (test.want == Clean) {
			t.Errorf("%s: Err() = %v, want nil only for clean", name, err)
		}

		if err != nil && !strings.Contains(err.Error(), ": "+test.want.String()+":") {
			t.Errorf("%s: Err() = %q, which does not name %s", name, err, test.want)
		}
	}
}

func TestErrNamesTheTool(t *testing.T) {
	i := clean()
	i.Results = []Result{planted}

	want := "golangci-lint 2.15.0: findings: 1 results"
	if err := i.Err(); err == nil || err.Error() != want {
		t.Errorf("Err() = %v, want %q", err, want)
	}

	i = clean()
	i.Properties.Examined, i.Artifacts = 0, nil

	want = "golangci-lint 2.15.0: could not run: it examined nothing"
	if err := i.Err(); err == nil || err.Error() != want {
		t.Errorf("Err() = %v, want %q", err, want)
	}

	if err := new(Invocation).Err(); err == nil || !strings.HasPrefix(err.Error(), "unnamed tool:") {
		t.Errorf("Err() of the zero value = %v, want it to name an unnamed tool", err)
	}
}

func TestOutcomeString(t *testing.T) {
	for outcome, want := range map[Outcome]string{
		CouldNotRun: "could not run",
		Findings:    "findings",
		Clean:       "clean",
		Outcome(7):  "Outcome(7)",
	} {
		if got := outcome.String(); got != want {
			t.Errorf("Outcome(%d).String() = %q, want %q", int(outcome), got, want)
		}
	}
}

func TestJSONRoundTrip(t *testing.T) {
	findings := clean()
	findings.Results = []Result{planted}

	nothing := clean()
	nothing.Properties.Examined, nothing.Artifacts = 0, nil

	for _, i := range []Invocation{clean(), findings, nothing, {}} {
		data, err := json.Marshal(i)
		if err != nil {
			t.Fatal(err)
		}

		var got Invocation
		if err := json.Unmarshal(data, &got); err != nil {
			t.Fatal(err)
		}

		if !reflect.DeepEqual(got, i) {
			t.Errorf("round trip of %s = %+v, want %+v", data, got, i)
		}

		if got.Outcome() != i.Outcome() {
			t.Errorf("round trip of %s: outcome %s, want %s", data, got.Outcome(), i.Outcome())
		}
	}
}

// TestSARIFNames holds the JSON to SARIF's own field names, so a SARIF run's
// tool and results decode into a receipt as they are.
func TestSARIFNames(t *testing.T) {
	const run = `{
		"tool": {"driver": {"name": "gosec", "version": "2.22.0"}},
		"executionSuccessful": true,
		"properties": {"examined": 1},
		"artifacts": [{"location": {"uri": "main.go"}}],
		"results": [{
			"ruleId": "G101",
			"message": {"text": "Potential hardcoded credentials"},
			"locations": [{"physicalLocation": {
				"artifactLocation": {"uri": "main.go"},
				"region": {"startLine": 7}
			}}]
		}]
	}`

	var i Invocation
	if err := json.Unmarshal([]byte(run), &i); err != nil {
		t.Fatal(err)
	}

	want := Invocation{
		Tool:                Tool{Driver: ToolComponent{Name: "gosec", Version: "2.22.0"}},
		ExecutionSuccessful: true,
		Properties:          Properties{Examined: 1},
		Artifacts:           []Artifact{{Location: ArtifactLocation{URI: "main.go"}}},
		Results: []Result{{
			RuleID:  "G101",
			Message: Message{Text: "Potential hardcoded credentials"},
			Locations: []Location{{PhysicalLocation: PhysicalLocation{
				ArtifactLocation: ArtifactLocation{URI: "main.go"},
				Region:           Region{StartLine: 7},
			}}},
		}},
	}
	if !reflect.DeepEqual(i, want) {
		t.Errorf("Unmarshal = %+v, want %+v", i, want)
	}

	if i.Outcome() != Findings {
		t.Errorf("Outcome() = %s, want %s", i.Outcome(), Findings)
	}
}
